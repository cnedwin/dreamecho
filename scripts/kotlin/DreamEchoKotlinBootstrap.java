import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.*;
import java.util.zip.*;
import javax.tools.*;

/** JDK-only bootstrap; avoids javac's Windows ZipFS close failure. */
class DreamEchoKotlinBootstrap {
    static final long MAX_JAR_BYTES=128L*1024*1024, MAX_CLASS_BYTES=16L*1024*1024;
    static final class JarClass extends SimpleJavaFileObject {
        final String binaryName;
        final ZipFile archive;
        final ZipEntry entry;
        JarClass(String binaryName,ZipFile archive,ZipEntry entry) {
            super(URI.create("dreamecho:///"+binaryName.replace('.','/')+".class"),Kind.CLASS);
            this.binaryName=binaryName; this.archive=archive; this.entry=entry;
        }
        @Override public InputStream openInputStream() throws IOException { return archive.getInputStream(entry); }
    }
    static final class CompiledClass extends SimpleJavaFileObject {
        final ByteArrayOutputStream bytes=new ByteArrayOutputStream();
        CompiledClass(String name,Kind kind) { super(URI.create("dreamecho:///"+name.replace('.','/')+kind.extension),kind); }
        @Override public OutputStream openOutputStream() { return bytes; }
    }
    static final class Source extends SimpleJavaFileObject {
        final String source;
        Source(Path path) throws IOException { super(path.toUri(),Kind.SOURCE); source=Files.readString(path,StandardCharsets.UTF_8); }
        @Override public CharSequence getCharContent(boolean ignoreEncodingErrors) { return source; }
    }
    static final class ReadOnlyJars extends ForwardingJavaFileManager<StandardJavaFileManager> {
        final Map<String,JarClass> classes=new LinkedHashMap<>();
        final Map<String,List<JarClass>> packages=new HashMap<>();
        final Map<String,CompiledClass> output=new HashMap<>();
        ReadOnlyJars(StandardJavaFileManager standard,List<ZipFile> archives) throws IOException {
            super(standard);
            long bytes=0; int count=0;
            for (ZipFile archive:archives) {
                Enumeration<? extends ZipEntry> entries=archive.entries();
                while(entries.hasMoreElements()) {
                    ZipEntry entry=entries.nextElement();
                    if (++count>100000 || entry.getSize()<0 || entry.getSize()>MAX_CLASS_BYTES || (bytes+=entry.getSize())>512L*1024*1024) throw new IOException();
                    String name=entry.getName();
                    if (!name.endsWith(".class") || name.startsWith("META-INF/") || name.equals("module-info.class")) continue;
                    if (name.contains("\\") || name.startsWith("/") || name.contains("../")) throw new IOException();
                    String binaryName=name.substring(0,name.length()-6).replace('/','.');
                    if (classes.containsKey(binaryName)) continue;
                    JarClass item=new JarClass(binaryName,archive,entry);
                    classes.put(binaryName,item);
                    String packageName=binaryName.contains(".") ? binaryName.substring(0,binaryName.lastIndexOf('.')) : "";
                    packages.computeIfAbsent(packageName,key->new ArrayList<>()).add(item);
                }
            }
        }
        @Override public Iterable<JavaFileObject> list(Location location,String packageName,Set<JavaFileObject.Kind> kinds,boolean recurse) throws IOException {
            if (location==StandardLocation.CLASS_PATH) {
                List<JavaFileObject> found=new ArrayList<>();
                if (kinds.contains(JavaFileObject.Kind.CLASS)) {
                    if (!recurse) found.addAll(packages.getOrDefault(packageName,List.of()));
                    else for (var item:packages.entrySet())
                        if (item.getKey().equals(packageName) || item.getKey().startsWith(packageName+".")) found.addAll(item.getValue());
                }
                return found;
            }
            return super.list(location,packageName,kinds,recurse);
        }
        @Override public String inferBinaryName(Location location,JavaFileObject file) {
            return file instanceof JarClass item ? item.binaryName : super.inferBinaryName(location,file);
        }
        @Override public JavaFileObject getJavaFileForInput(Location location,String className,JavaFileObject.Kind kind) throws IOException {
            if (location==StandardLocation.CLASS_PATH && kind==JavaFileObject.Kind.CLASS) return classes.get(className);
            return super.getJavaFileForInput(location,className,kind);
        }
        @Override public JavaFileObject getJavaFileForOutput(Location location,String className,JavaFileObject.Kind kind,FileObject sibling) throws IOException {
            if (location!=StandardLocation.CLASS_OUTPUT || kind!=JavaFileObject.Kind.CLASS ||
                !(className.equals("DreamEchoKotlinPsi") || className.startsWith("DreamEchoKotlinPsi$")) || output.size()>32) throw new IOException();
            CompiledClass item=new CompiledClass(className,kind); output.put(className,item); return item;
        }
    }
    static final class ParserLoader extends URLClassLoader {
        final Map<String,CompiledClass> compiled;
        ParserLoader(URL[] dependencies,Map<String,CompiledClass> compiled) {
            super(dependencies,ClassLoader.getPlatformClassLoader()); this.compiled=compiled;
        }
        @Override protected Class<?> findClass(String name) throws ClassNotFoundException {
            CompiledClass item=compiled.get(name);
            if (item==null) return super.findClass(name);
            byte[] bytes=item.bytes.toByteArray();
            if (bytes.length>4*1024*1024) throw new ClassNotFoundException();
            return defineClass(name,bytes,0,bytes.length);
        }
    }
    public static void main(String[] args) {
        List<ZipFile> archives=new ArrayList<>();
        try {
            if (Runtime.version().feature()!=21 || args.length<2 || args.length>17) throw new IllegalArgumentException();
            Path source=Path.of(args[0]);
            if (!source.getFileName().toString().equals("DreamEchoKotlinPsi.java") || Files.size(source)>256*1024) throw new IllegalArgumentException();
            URL[] dependencies=new URL[args.length-1]; long jarBytes=0;
            for (int i=1;i<args.length;i++) {
                Path path=Path.of(args[i]);
                if (!path.getFileName().toString().endsWith(".jar") || (jarBytes+=Files.size(path))>MAX_JAR_BYTES) throw new IllegalArgumentException();
                dependencies[i-1]=path.toUri().toURL(); archives.add(new ZipFile(path.toFile()));
            }
            JavaCompiler compiler=ToolProvider.getSystemJavaCompiler();
            if (compiler==null) throw new IllegalStateException();
            DiagnosticCollector<JavaFileObject> diagnostics=new DiagnosticCollector<>();
            StandardJavaFileManager standard=compiler.getStandardFileManager(diagnostics,Locale.ROOT,StandardCharsets.UTF_8);
            standard.setLocationFromPaths(StandardLocation.CLASS_PATH,List.of());
            try (ReadOnlyJars manager=new ReadOnlyJars(standard,archives)) {
                StringWriter messages=new StringWriter();
                boolean success=compiler.getTask(messages,manager,diagnostics,List.of("-proc:none","-source","21","-target","21","-encoding","UTF-8"),null,List.of(new Source(source))).call();
                if (!success || !messages.toString().isBlank() || diagnostics.getDiagnostics().stream().anyMatch(item->item.getKind()==Diagnostic.Kind.ERROR)) throw new IllegalStateException();
                if (!manager.output.containsKey("DreamEchoKotlinPsi")) throw new IllegalStateException();
                try (ParserLoader loader=new ParserLoader(dependencies,manager.output)) {
                    Class<?> parser=loader.loadClass("DreamEchoKotlinPsi");
                    var main=parser.getDeclaredMethod("main",String[].class); main.setAccessible(true);
                    main.invoke(null,(Object)new String[0]);
                }
            }
        } catch (Throwable failure) {
            System.err.println("Kotlin PSI bootstrap failed: "+failure.getClass().getSimpleName());
            System.exit(1);
        } finally {
            for (ZipFile archive:archives) try { archive.close(); } catch (IOException failure) {
                System.err.println("Kotlin PSI dependency close failed"); System.exit(1);
            }
        }
    }
}
