"""A string rejection predicate preserves type shape; structural negation stays closed."""
import ast,typing,unittest
from scripts.dreamecho_generate import render_types

class AddressStringCodegenTests(unittest.TestCase):
    def test_exact_string_pattern_negation_generates_plain_string_not_any(self):
        schema={'$defs':{'Address':{'type':'object','additionalProperties':False,'properties':{'text':{'type':'string','minLength':1,'maxLength':80,'not':{'pattern':'[\\x00-\\x1f\\x7f]|^[ ]+$'}}},'required':['text']}}}
        ts,py=render_types(schema);ast.parse(py);namespace={'__name__':'address_codegen_probe'};exec(compile(py,'<generated declarations>','exec'),namespace)
        self.assertIn('readonly text: string',ts)
        self.assertEqual(typing.get_type_hints(namespace['Address'],globalns=namespace,localns=namespace)['text'],str)

    def test_negation_requires_exact_nonunion_string_type(self):
        for kind in ('object','array','integer','null',['string','null'],None):
            schema={'$defs':{'Address':{'type':kind,'not':{'pattern':'x'}}}}
            with self.subTest(kind=kind),self.assertRaises(ValueError):render_types(schema)

    def test_negation_predicate_has_one_string_pattern_and_no_unknown_keys(self):
        for predicate in (False,True,None,{},[],{'pattern':5},{'pattern':False},{'pattern':['x']},{'pattern':'x','type':'string'},{'pattern':'x','unknown':True},{'required':['body']}):
            with self.subTest(predicate=predicate),self.assertRaises(ValueError):render_types({'$defs':{'Address':{'type':'string','not':predicate}}})

    def test_negation_cannot_hide_structural_or_reference_branches(self):
        extras=({'oneOf':[{'type':'string'},{'type':'null'}]},{'$ref':'#/$defs/Other'},{'anyOf':[{'type':'string'}]},{'allOf':[{'type':'string'}]},{'properties':{'body':{'type':'string'}}},{'items':{'type':'string'}},{'enum':['x']},{'const':'x'})
        for extra in extras:
            with self.subTest(extra=extra),self.assertRaises(ValueError):render_types({'$defs':{'Other':{'type':'string'},'Address':{'type':'string','not':{'pattern':'x'},**extra}}})

if __name__=='__main__':unittest.main()
