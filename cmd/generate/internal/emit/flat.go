package emit

import (
	"go/ast"
	"go/token"

	"github.com/maccavelli/acp-go-sdk2/cmd/generate/internal/model"
)

// gatedFields names the Go fields flat decodes only under some
// discriminator values.
func gatedFields(flat *model.Flat) map[string]bool {
	out := map[string]bool{}
	if flat == nil {
		return out
	}
	for _, g := range flat.Gates {
		out[g.Field] = true
	}
	return out
}

// flatDecode returns the statements of a Flat variant's decodeKeys that
// follow the decode of its fields into a: read the union's discriminator
// from the folded map m, as the union's own decoder reads it; leave each
// gated field nil unless the discriminator holds one of its values; and run
// keep, which keeps the undeclared keys in Extra, only when the
// discriminator is present, not null, a string, and a value no member names,
// the union's catch-all case
// (0061-MADR-carry-the-idle-error-object-and-close-the-0059-follow-ups.md,
// D5, D6).
func flatDecode(f *goFile, fields []*model.Field, flat *model.Flat, keep []ast.Stmt) []ast.Stmt {
	zero := map[string]ast.Expr{}
	for _, fld := range fields {
		switch fld.Type.Kind {
		case model.RefPointer, model.RefSlice, model.RefMap, model.RefRaw:
			zero[fld.Name] = nilExpr()
		default:
			zero[fld.Name] = star(call(id("new"), typeAST(f, fld.Type)))
		}
	}
	unmarshal := call(f.qual(pkgJSON, "Unmarshal"), id("_raw"), addr(id("_disc")))
	body := []ast.Stmt{
		define(exprs(id("_disc"), id("_set")), str(""), boolLit(false)),
		ifStmt(define(exprs(id("_raw"), id("_ok")), index(id("m"), str(flat.Disc))),
			binary(id("_ok"), token.LAND, binary(call(id("string"), id("_raw")), token.NEQ, str(schemaTypeNull))),
			assign(exprs(id("_set")), binary(unmarshal, token.EQL, nilExpr()))),
	}
	for _, g := range flat.Gates {
		var other ast.Expr
		for _, v := range g.Values {
			c := binary(id("_disc"), token.NEQ, str(v))
			if other == nil {
				other = c
			} else {
				other = binary(other, token.LAND, c)
			}
		}
		if len(g.Values) > 1 {
			other = paren(other)
		}
		body = append(body, ifStmt(nil, binary(not(id("_set")), token.LOR, other),
			assign(exprs(dot("a", g.Field)), zero[g.Field])))
	}
	if len(keep) == 0 {
		if len(flat.Gates) == 0 {
			body = append(body, assign(exprs(id("_")), id("_disc")))
		}
		return body
	}
	body = append(body, define(exprs(id("_keep")), id("_set")))
	if len(flat.Named) > 0 {
		var named []ast.Expr
		for _, v := range flat.Named {
			named = append(named, str(v))
		}
		body = append(body, switchStmt(id("_disc"), caseOf(named, assign(exprs(id("_keep")), boolLit(false)))))
	}
	return append(body, ifStmt(nil, id("_keep"), keep...))
}
