import com.google.gson.*;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.*;
import org.jetbrains.kotlin.cli.jvm.compiler.EnvironmentConfigFiles;
import org.jetbrains.kotlin.cli.jvm.compiler.KotlinCoreEnvironment;
import org.jetbrains.kotlin.config.CompilerConfiguration;
import org.jetbrains.kotlin.lexer.KtTokens;
import org.jetbrains.kotlin.com.intellij.openapi.Disposable;
import org.jetbrains.kotlin.com.intellij.openapi.util.Disposer;
import org.jetbrains.kotlin.com.intellij.psi.PsiElement;
import org.jetbrains.kotlin.com.intellij.psi.PsiErrorElement;
import org.jetbrains.kotlin.psi.*;

/** Parse source as data with the pinned Kotlin PSI. No application code is loaded. */
class DreamEchoKotlinPsi {
    static final Gson JSON = new GsonBuilder().serializeNulls().disableHtmlEscaping().create();
    static final int MAX_BYTES = 16 * 1024 * 1024;
    static Map<String,Object> fact(String name, String kind, PsiElement node, String source) {
        int offset = node.getTextOffset();
        int line = 1, column = 1;
        for (int i=0; i<offset; i++) {
            if (source.charAt(i)=='\n') { line++; column=1; } else column++;
        }
        Map<String,Object> result = new LinkedHashMap<>();
        result.put("name", name); result.put("kind",kind);
        result.put("line", line); result.put("column", column);
        return result;
    }
    static String typeName(KtUserType type) {
        String name=type.getReferencedName();
        if (name==null) return null;
        return type.getQualifier()==null ? name : typeName(type.getQualifier())+"."+name;
    }
    static String expressionName(KtExpression expression) {
        if (expression instanceof KtNameReferenceExpression name) return name.getReferencedName();
        if (expression instanceof KtQualifiedExpression qualified) {
            String receiver=expressionName(qualified.getReceiverExpression());
            String selector=expressionName(qualified.getSelectorExpression());
            return receiver==null || selector==null ? null : receiver+"."+selector;
        }
        if (expression instanceof KtCallExpression call) return expressionName(call.getCalleeExpression());
        if (expression instanceof KtParenthesizedExpression parenthesized)
            return expressionName(parenthesized.getExpression());
        return null;
    }
    static KtNameReferenceExpression rootReference(PsiElement element) {
        if (element instanceof KtNameReferenceExpression reference) return reference;
        if (element instanceof KtQualifiedExpression qualified) return rootReference(qualified.getReceiverExpression());
        if (element instanceof KtCallExpression call) return rootReference(call.getCalleeExpression());
        if (element instanceof KtParenthesizedExpression parenthesized) return rootReference(parenthesized.getExpression());
        if (element instanceof KtCallableReferenceExpression callable)
            return callable.getReceiverExpression()==null ? rootReference(callable.getCallableReference()) : rootReference(callable.getReceiverExpression());
        return null;
    }
    static boolean contains(PsiElement scope,PsiElement element) {
        for (PsiElement current=element;current!=null;current=current.getParent()) if (current==scope) return true;
        return false;
    }
    static boolean parameter(KtParameter parameter,String name) {
        if (name.equals(parameter.getName())) return true;
        KtDestructuringDeclaration destructuring=parameter.getDestructuringDeclaration();
        return destructuring!=null && destructuring.getEntries().stream().anyMatch(entry->name.equals(entry.getName()));
    }
    static boolean valueDeclaration(KtDeclaration declaration,String name,boolean called) {
        if (declaration instanceof KtDestructuringDeclaration destructuring)
            return destructuring.getEntries().stream().anyMatch(entry->name.equals(entry.getName()));
        if (!(declaration instanceof KtNamedDeclaration named) || !name.equals(named.getName())) return false;
        return declaration instanceof KtProperty || declaration instanceof KtObjectDeclaration ||
            called && (declaration instanceof KtNamedFunction || declaration instanceof KtClass || declaration instanceof KtTypeAlias);
    }
    /** Conservative lexical value binding only, never inferred type resolution. */
    static boolean bound(PsiElement element) {
        KtNameReferenceExpression root=rootReference(element);
        if (root==null) return false;
        String name=root.getReferencedName();
        boolean called=root.getParent() instanceof KtCallExpression call && call.getCalleeExpression()==root;
        boolean functionSeen=false;
        boolean outerInstanceVisible=true;
        boolean outerLexicalVisible=true;
        for (PsiElement scope=element;scope!=null;scope=scope.getParent()) {
            if (outerLexicalVisible && scope instanceof KtFunction function) {
                boolean inBody=contains(function.getBodyExpression(),element);
                for (KtParameter item:function.getValueParameters())
                    if (parameter(item,name) && (inBody || item.getTextOffset()<element.getTextOffset() && !contains(item,element))) return true;
                if (called && scope instanceof KtNamedFunction functionName && name.equals(functionName.getName())) return true;
                functionSeen=true;
                // An implicit lambda 'it' depends on inferred arity. Without
                // FIR it stays unbound; explicit parameters are unambiguous.
            }
            if (outerLexicalVisible && scope instanceof KtBlockExpression block)
                for (KtExpression statement:block.getStatements()) {
                    if (statement.getTextOffset()>=element.getTextOffset()) break;
                    if (!contains(statement,element) && statement instanceof KtDeclaration declaration && valueDeclaration(declaration,name,called)) return true;
                }
            if (scope instanceof KtClassOrObject type) {
                for (KtDeclaration declaration:type.getDeclarations()) {
                    boolean staticDeclaration=declaration instanceof KtClassOrObject || declaration instanceof KtTypeAlias;
                    if ((outerInstanceVisible || type instanceof KtObjectDeclaration || staticDeclaration) &&
                        !(declaration instanceof KtProperty && contains(declaration,element)) &&
                        valueDeclaration(declaration,name,called)) return true;
                    if (declaration instanceof KtObjectDeclaration object && object.isCompanion())
                        for (KtDeclaration member:object.getDeclarations()) if (valueDeclaration(member,name,called)) return true;
                }
                for (KtParameter item:type.getPrimaryConstructorParameters())
                    if (outerInstanceVisible && parameter(item,name) && (item.hasValOrVar() || !functionSeen)) return true;
                // A member class/object captures no enclosing instance unless
                // explicitly inner. Local classes and object expressions retain
                // their ordinary lexical closure; companion members stay static.
                if (type.getParent() instanceof KtClassBody &&
                    !(type instanceof KtClass nested && nested.hasModifier(KtTokens.INNER_KEYWORD)))
                    { outerInstanceVisible=false; outerLexicalVisible=false; }
            }
            if (outerLexicalVisible && scope instanceof KtCatchClause clause && clause.getCatchParameter()!=null && contains(clause.getCatchBody(),element) && parameter(clause.getCatchParameter(),name)) return true;
            if (outerLexicalVisible && scope instanceof KtForExpression loop && contains(loop.getBody(),element)) {
                if (loop.getLoopParameter()!=null && parameter(loop.getLoopParameter(),name)) return true;
                KtDestructuringDeclaration destructuring=loop.getDestructuringDeclaration();
                if (destructuring!=null && destructuring.getEntries().stream().anyMatch(entry->name.equals(entry.getName()))) return true;
            }
            if (outerLexicalVisible && scope instanceof KtWhenExpression when && when.getSubjectVariable()!=null && when.getEntries().stream().anyMatch(entry->contains(entry,element)) && valueDeclaration(when.getSubjectVariable(),name,false)) return true;
            if (scope instanceof KtFile file)
                for (KtDeclaration declaration:file.getDeclarations())
                    if (!(declaration instanceof KtProperty && contains(declaration,element)) && valueDeclaration(declaration,name,called)) return true;
        }
        return false;
    }
    static boolean called(PsiElement element) {
        KtNameReferenceExpression root=rootReference(element);
        return root!=null && root.getParent() instanceof KtCallExpression call && call.getCalleeExpression()==root;
    }
    static String kind(KtDeclaration declaration) {
        if (declaration instanceof KtTypeAlias) return "typealias";
        if (declaration instanceof KtObjectDeclaration) return "object";
        if (declaration instanceof KtClass) return "class";
        if (declaration instanceof KtNamedFunction) return "function";
        if (declaration instanceof KtProperty) return "property";
        return "declaration";
    }
    static boolean selector(KtNameReferenceExpression reference) {
        PsiElement target=reference;
        if (target.getParent() instanceof KtCallExpression call && call.getCalleeExpression()==target) target=call;
        return target.getParent() instanceof KtQualifiedExpression qualified && qualified.getSelectorExpression()==target;
    }
    static void declaration(KtDeclaration declaration, String prefix, String source,
                            List<Map<String,Object>> declarations) {
        if (!(declaration instanceof KtNamedDeclaration named) || named.getName()==null) return;
        String name=prefix+named.getName();
        declarations.add(fact(name,kind(declaration),declaration,source));
        if (declaration instanceof KtClassOrObject type)
            for (KtDeclaration child:type.getDeclarations()) declaration(child,name+".",source,declarations);
    }
    static Map<String,Object> parse(KtPsiFactory factory, JsonObject input, int index) throws Exception {
        String path=input.get("path").getAsString(), source=input.get("source").getAsString();
        String hash=input.get("sha256").getAsString();
        String actual="sha256:"+HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(source.getBytes(StandardCharsets.UTF_8)));
        if (!hash.equals(actual) || !path.endsWith(".kt") || source.getBytes(StandardCharsets.UTF_8).length>1024*1024)
            throw new IllegalArgumentException();
        KtFile file=factory.createFile("source_"+index+".kt",source);
        List<Map<String,Object>> imports=new ArrayList<>(), declarations=new ArrayList<>(), references=new ArrayList<>();
        for (KtImportDirective item:file.getImportDirectives()) {
            if (item.getImportedFqName()==null) throw new IllegalArgumentException();
            Map<String,Object> value=fact(item.getImportedFqName().asString(),"import",item,source);
            value.remove("kind"); value.put("alias",item.getAliasName()); value.put("star",item.isAllUnder());
            imports.add(value);
        }
        for (KtDeclaration item:file.getDeclarations()) declaration(item,"",source,declarations);
        final List<Map<String,Object>> errors=new ArrayList<>();
        file.accept(new KtTreeVisitorVoid() {
            @Override public void visitElement(PsiElement element) {
                if (element instanceof PsiErrorElement && errors.isEmpty()) {
                    Map<String,Object> error=fact("syntax_error","error",element,source);
                    error.remove("name"); error.remove("kind"); error.put("code","syntax_error");
                    errors.add(error);
                }
                if (element instanceof KtImportDirective || element instanceof KtPackageDirective) return;
                String name=null, kind=null;
                if (element instanceof KtClassLiteralExpression) { name="<class-literal>"; kind="class-literal"; }
                else if (element instanceof KtUserType type && !(element.getParent() instanceof KtUserType)) { name=typeName(type); kind="type"; }
                else if (element instanceof KtQualifiedExpression qualified && !qualifiedReceiver(element)) { name=expressionName(qualified); kind="qualified"; }
                else if (element instanceof KtCallableReferenceExpression callable) {
                    String receiver=expressionName(callable.getReceiverExpression());
                    name=(receiver==null ? "" : receiver+".")+callable.getCallableReference().getReferencedName(); kind="callable";
                }
                else if (element instanceof KtNameReferenceExpression reference) { name=reference.getReferencedName(); kind=selector(reference) ? "selector" : "name"; }
                if (name!=null && !name.isBlank()) {
                    Map<String,Object> reference=fact(name,kind,element,source);
                    reference.put("bound",bound(element));
                    reference.put("called",called(element));
                    references.add(reference);
                }
                if (references.size()>100000) throw new IllegalArgumentException();
                super.visitElement(element);
            }
        });
        Map<String,Object> output=new LinkedHashMap<>();
        output.put("path",path); output.put("sha256",hash); output.put("package",file.getPackageFqName().asString());
        output.put("imports",imports); output.put("declarations",declarations); output.put("references",references); output.put("error",errors.isEmpty() ? null : errors.getFirst());
        return output;
    }
    static boolean qualifiedReceiver(PsiElement node) {
        PsiElement parent=node.getParent();
        if (parent instanceof KtQualifiedExpression qualified && qualified.getReceiverExpression()==node) return true;
        return parent instanceof KtCallExpression call && call.getCalleeExpression()==node &&
            parent.getParent() instanceof KtQualifiedExpression qualified && qualified.getReceiverExpression()==parent;
    }
    public static void main(String[] args) {
        Disposable disposable=null;
        try {
            if (args.length!=0) throw new IllegalArgumentException();
            byte[] bytes=System.in.readNBytes(MAX_BYTES+1);
            if (bytes.length>MAX_BYTES) throw new IllegalArgumentException();
            JsonObject request=JsonParser.parseString(new String(bytes,StandardCharsets.UTF_8)).getAsJsonObject();
            if (!request.keySet().equals(Set.of("schemaVersion","sources")) || !"1".equals(request.get("schemaVersion").getAsString())) throw new IllegalArgumentException();
            JsonArray input=request.getAsJsonArray("sources");
            if (input.isEmpty() || input.size()>4096) throw new IllegalArgumentException();
            disposable=Disposer.newDisposable("dreamecho-kotlin-psi");
            KotlinCoreEnvironment environment=KotlinCoreEnvironment.createForProduction(disposable,new CompilerConfiguration(),EnvironmentConfigFiles.JVM_CONFIG_FILES);
            KtPsiFactory factory=new KtPsiFactory(environment.getProject(),false);
            List<Map<String,Object>> sources=new ArrayList<>();
            Set<String> paths=new HashSet<>();
            for (int i=0;i<input.size();i++) {
                JsonObject item=input.get(i).getAsJsonObject();
                if (!item.keySet().equals(Set.of("path","sha256","source")) || !paths.add(item.get("path").getAsString())) throw new IllegalArgumentException();
                sources.add(parse(factory,item,i));
            }
            System.out.println(JSON.toJson(Map.of("schemaVersion","1","parserVersion","kotlin-2.4.10-psi","sources",sources)));
        } catch (Throwable failure) {
            System.err.println("Kotlin PSI extraction failed: "+failure.getClass().getSimpleName());
            System.exit(1);
        } finally {
            if (disposable!=null) Disposer.dispose(disposable);
        }
    }
}
