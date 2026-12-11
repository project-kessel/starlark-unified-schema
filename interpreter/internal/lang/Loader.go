package lang

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"
)

type Loader struct {
	path         string
	modules      map[string]starlark.StringDict
	opts         *syntax.FileOptions
	predeclared  starlark.StringDict
	builtinDocs  map[string]BuiltinDoc
	reader       sourceFileReader
	module_names []string
	metadata     map[resourceType]meta

	// Builtins run while a module is executing, long before the processor walks
	// anything, so their effects are buffered here and keyed by the module that
	// made the call. Scoping per module keeps them consistent with resources:
	// a module only pulled in via load() contributes nothing unless it is
	// processed in its own right.
	currentModule  string
	extensionCalls map[string][]extensionReferenceCall
	reporters      map[string]string
}

func NewLoader(path string) *Loader {
	return NewLoaderForReader(path, &filesystemSourceFileReader{root: path})
}

func NewLoaderForReader(path string, reader sourceFileReader) *Loader {
	l := &Loader{
		path:    path,
		modules: map[string]starlark.StringDict{},
		// Defaults matter here: LoadBindsGlobally must stay false so load()ed
		// names bind file-locally rather than becoming globals of the importing
		// module. The docs generator reads a module's globals to find the symbols
		// it defines, and would otherwise re-document the whole DSL under every
		// schema file that loads it.
		opts:           &syntax.FileOptions{},
		predeclared:    starlark.StringDict{},
		builtinDocs:    map[string]BuiltinDoc{},
		module_names:   nil,
		reader:         reader,
		metadata:       nil,
		extensionCalls: map[string][]extensionReferenceCall{},
		reporters:      map[string]string{},
	}

	registerDefaultBuiltins(l)

	return l
}

func (l *Loader) SetMetadata(metadata map[resourceType]meta) {
	l.metadata = metadata
}

func (l *Loader) Load(thread *starlark.Thread, name string) (starlark.StringDict, error) {
	if m, ok := l.modules[name]; ok {
		return m, nil
	}

	location := path.Join(l.path, name)
	absRoot, err := filepath.Abs(l.path)
	if err != nil {
		return nil, fmt.Errorf("error resolving source directory %s: %w", l.path, err)
	}
	absLocation, err := filepath.Abs(location)
	if err != nil {
		return nil, fmt.Errorf("error resolving module path %s: %w", location, err)
	}
	if !strings.HasPrefix(absLocation, absRoot+string(os.PathSeparator)) {
		return nil, fmt.Errorf("module path %q escapes source directory %s", name, l.path)
	}
	contents, err := l.reader.ReadFile(location)
	if err != nil {
		return nil, err
	}

	// Load recurses when a module load()s another, and is single-threaded, so
	// saving and restoring the previous value is a sufficient stack.
	previousModule := l.currentModule
	l.currentModule = name
	// A failed load may be retried; do not keep its reporter declaration.
	delete(l.reporters, name)
	globals, err := starlark.ExecFileOptions(l.opts, thread, name, contents, l.predeclared)
	l.currentModule = previousModule
	if err != nil {
		return nil, fmt.Errorf("error executing file %s: %w", name, err)
	}

	err = l.recordMetadata(globals)
	if err != nil {
		return nil, err
	}

	l.modules[name] = globals

	return globals, nil
}

func (l *Loader) recordMetadata(globals starlark.StringDict) error {
	if l.metadata == nil {
		return nil
	}

	for typeName, value := range globals {
		if obj, ok := value.(*starlarkstruct.Struct); ok {

			isResource, err := isResource(obj)
			if err != nil {
				return fmt.Errorf("error checking if %s is a resource: %w", typeName, err)
			}
			if !isResource {
				continue
			}

			idType, err := getStructAttr("id_type", obj)
			if err != nil {
				return fmt.Errorf("error getting id type for %s: %w", typeName, err)
			}

			reporter, err := getStringAttr("reporter", obj)
			if err != nil {
				return fmt.Errorf("error getting reporter for %s: %w", typeName, err)
			}

			l.metadata[obj] = meta{
				reporter: reporter,
				typeName: typeName,
				idType:   idType,
			}
		}
	}

	return nil
}

// recordExtensionReference buffers a call_ksl_extension made by the module
// currently executing.
func (l *Loader) recordExtensionReference(reporter string, name string, namespace string, params map[string]string) {
	l.extensionCalls[l.currentModule] = append(l.extensionCalls[l.currentModule], extensionReferenceCall{
		reporter:  reporter,
		name:      name,
		namespace: namespace,
		params:    params,
	})
}

// extensionReferences returns the calls made by a module, in source order. The
// module cache in Load means a module executes only once, so calls survive to
// be drained when that module is later processed in its own right.
func (l *Loader) extensionReferences(module string) []extensionReferenceCall {
	return l.extensionCalls[module]
}

func (l *Loader) GetAllModuleNames() ([]string, error) {
	if l.module_names != nil {
		return l.module_names, nil
	}

	filepaths, err := l.reader.ListFiles(l.path)
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(filepaths))

	for _, path := range filepaths {
		if filepath.Ext(path) != ".star" {
			continue
		}

		names = append(names, path)
	}

	l.module_names = names

	return names, nil
}

// BuiltinCallback is the Go implementation of a predeclared builtin. It is an
// alias rather than a defined type so callers can keep passing bare func
// literals.
type BuiltinCallback = func(thread *starlark.Thread, fn *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error)

// BuiltinDoc describes a predeclared builtin for the generated API reference.
type BuiltinDoc struct {
	Name      string
	Signature string // Starlark call syntax, e.g. `struct(**fields)`
	Doc       string
}

// RegisterBuiltin adds a predeclared global, available to every module without
// a load().
//
// Signature and doc are required: unlike a Starlark def, a *starlark.Builtin
// exposes only its name at runtime, so neither can be recovered by
// introspection. Both feed schema/API.md, which is the only reference schema
// authors have for these names.
func (l *Loader) RegisterBuiltin(name, signature, doc string, callback BuiltinCallback) {
	l.predeclared[name] = starlark.NewBuiltin(name, callback)
	l.builtinDocs[name] = BuiltinDoc{Name: name, Signature: signature, Doc: doc}
}

// BuiltinDocs returns every registered builtin, sorted by name.
func (l *Loader) BuiltinDocs() []BuiltinDoc {
	names := make([]string, 0, len(l.builtinDocs))
	for name := range l.builtinDocs {
		names = append(names, name)
	}
	sort.Strings(names)

	docs := make([]BuiltinDoc, 0, len(names))
	for _, name := range names {
		docs = append(docs, l.builtinDocs[name])
	}

	return docs
}

type sourceFileReader interface {
	ReadFile(path string) ([]byte, error)
	ListFiles(path string) ([]string, error)
}

type filesystemSourceFileReader struct {
	root string
}

// ReadFile binds reads to the configured root via os.Root, so a symlink
// inside the tree that points outside it cannot escape. The path passed by
// Load is the joined root and module name; it is re-expressed relative to
// the root here.
func (fs *filesystemSourceFileReader) ReadFile(path string) ([]byte, error) {
	rel, err := filepath.Rel(fs.root, path)
	if err != nil {
		return nil, err
	}

	root, err := os.OpenRoot(fs.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	return root.ReadFile(rel)
}

func (fs *filesystemSourceFileReader) ListFiles(root string) ([]string, error) {
	var names []string

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		names = append(names, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return nil, err
	}

	return names, nil
}

type InmemorySourceFileReader struct {
	path           string
	realSchemaPath string
	files          map[string][]byte
}

func NewInMemorySourceFileReader(path, realSchemaPath string) *InmemorySourceFileReader {
	return &InmemorySourceFileReader{
		path:           path,
		realSchemaPath: realSchemaPath,
		files:          map[string][]byte{},
	}
}

func (im *InmemorySourceFileReader) AddFile(path string, contents []byte) error {
	pathWithStem := filepath.Join(im.path, path)

	if _, exists := im.files[pathWithStem]; exists {
		return os.ErrExist
	}

	im.files[pathWithStem] = contents

	return nil
}

func (im *InmemorySourceFileReader) ReadFile(path string) ([]byte, error) {
	if contents, found := im.files[path]; found {
		return contents, nil
	} else {
		return nil, os.ErrNotExist
	}
}

func (im *InmemorySourceFileReader) ListFiles(path string) ([]string, error) {
	names := make([]string, 0, len(im.files))

	for name := range im.files {
		relative, err := filepath.Rel(path, name)
		if err != nil {
			return nil, err
		}

		if strings.HasPrefix(relative, "..") || relative == ".." {
			continue
		}

		names = append(names, relative)
	}

	return names, nil
}

var loadedRealSchemaFiles map[string][]byte = map[string][]byte{}

func (im *InmemorySourceFileReader) AddRealSchemaFile(path string) error {
	realPath := filepath.Join(im.realSchemaPath, path)

	if contents, ok := loadedRealSchemaFiles[realPath]; ok {
		return im.AddFile(path, contents)
	}
	contents, err := os.ReadFile(realPath)
	if err != nil {
		return err
	}
	loadedRealSchemaFiles[realPath] = contents
	return im.AddFile(path, contents)
}

type extensionReferenceCall struct {
	reporter  string
	name      string
	namespace string
	params    map[string]string
}

type resourceType *starlarkstruct.Struct

type meta struct {
	reporter string
	typeName string
	idType   *starlarkstruct.Struct
}
