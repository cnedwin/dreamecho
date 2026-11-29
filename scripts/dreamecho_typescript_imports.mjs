/** Parse governed source as data. This helper never imports or executes application modules. */
import ts from 'typescript';
import { readFileSync } from 'node:fs';

const files=JSON.parse(readFileSync(0,'utf8'));
if(!Array.isArray(files))throw new Error('Expected a source batch');
const results=files.map(({path,source})=>{
  if(typeof path!=='string'||typeof source!=='string')throw new Error('Invalid source entry');
  const kind=path.endsWith('.tsx')?ts.ScriptKind.TSX:path.endsWith('.jsx')?ts.ScriptKind.JSX:/\.[mc]?js$/.test(path)?ts.ScriptKind.JS:ts.ScriptKind.TS;
  const tree=ts.createSourceFile(path,source,ts.ScriptTarget.Latest,true,kind);
  if(tree.parseDiagnostics.length)return {path,imports:[],error:tree.parseDiagnostics.map(diagnostic=>{
    const line=tree.getLineAndCharacterOfPosition(diagnostic.start??0).line+1;
    return `line ${line}: ${ts.flattenDiagnosticMessageText(diagnostic.messageText,' ')}`;
  }).join('; ')};
  const imports=[];
  function add(specifier,node){
    const literal=specifier&&(ts.isStringLiteral(specifier)||ts.isNoSubstitutionTemplateLiteral(specifier));
    imports.push({name:literal?specifier.text:'<dynamic>',line:tree.getLineAndCharacterOfPosition(node.getStart(tree)).line+1});
  }
  function visit(node){
    if(ts.isImportDeclaration(node)||ts.isExportDeclaration(node)){
      if(node.moduleSpecifier)add(node.moduleSpecifier,node);
    }else if(ts.isImportEqualsDeclaration(node)&&ts.isExternalModuleReference(node.moduleReference)){
      add(node.moduleReference.expression,node);
    }else if(ts.isImportTypeNode(node)){
      add(ts.isLiteralTypeNode(node.argument)?node.argument.literal:undefined,node);
    }else if(ts.isCallExpression(node)){
      const expression=node.expression;
      const dynamic=expression.kind===ts.SyntaxKind.ImportKeyword;
      const require=ts.isIdentifier(expression)&&expression.text==='require';
      const moduleRequire=ts.isPropertyAccessExpression(expression)&&ts.isIdentifier(expression.expression)&&expression.expression.text==='module'&&expression.name.text==='require';
      if(dynamic||require||moduleRequire)add(node.arguments[0],node);
    }
    ts.forEachChild(node,visit);
  }
  visit(tree);
  return {path,imports,error:null};
});
process.stdout.write(JSON.stringify(results));
