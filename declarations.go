package particle

import "maps"

type declarationSet struct {
	names map[string]bool
}

func newDeclarationSet() *declarationSet {
	return &declarationSet{names: make(map[string]bool)}
}

func (d *declarationSet) collectIf(n *ifStmt, bound map[string]bool) {
	d.collectBlock(n.Then, bound)

	if n.Else == nil {
		return
	}

	if n.Else.If != nil {
		d.collectIf(n.Else.If, bound)

		return
	}

	d.collectBlock(n.Else.Block, bound)
}

func (d *declarationSet) collectBlock(body []*stmt, bound map[string]bool) {
	for _, s := range body {
		switch {
		case s.If != nil:
			d.collectIf(s.If, bound)
		case s.For != nil:
			nested := maps.Clone(bound)
			nested[s.For.First] = true

			if s.For.Second != "" {
				nested[s.For.Second] = true
			}

			d.collectBlock(s.For.Body, nested)
		case s.Assign != nil:
			if s.Assign.Op != "=" {
				continue
			}

			for _, lvalue := range s.Assign.Targets {
				if len(lvalue.Ops) != 0 || bound[lvalue.Root] {
					continue
				}

				d.names[lvalue.Root] = true
			}
		}
	}
}
