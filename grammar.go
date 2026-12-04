package particle

import (
	"fmt"
	"strconv"

	"github.com/alecthomas/participle/v2/lexer"
)

type file struct {
	Imports []*importStmt
	Body    []*stmt
}

type importStmt struct {
	Path  string
	Alias string
}

type stmt struct {
	If       *ifStmt
	For      *forStmt
	Return   *returnStmt
	Break    bool
	Continue bool
	Assign   *assignStmt
	Expr     expr
}

type returnStmt struct {
	Value expr
}

type ifStmt struct {
	Cond expr
	Then []*stmt
	Else *elseBranch
}

type elseBranch struct {
	If    *ifStmt
	Block []*stmt
}

type forStmt struct {
	First  string
	Second string
	Iter   expr
	Body   []*stmt
}

type assignStmt struct {
	Targets []*target
	Value   expr
}

type target struct {
	Root string
	Ops  []*targetOp
}

type targetOp struct {
	Index expr
	Field string
}

type expr interface {
	isExpr()
}

type literalKind int

const (
	literalNull literalKind = iota
	literalBool
	literalNumber
	literalString
)

type literalExpr struct {
	Kind  literalKind
	Value string
}

func (*literalExpr) isExpr() {}

type identExpr struct {
	Name string
}

func (*identExpr) isExpr() {}

type unaryExpr struct {
	Op    string
	Value expr
}

func (*unaryExpr) isExpr() {}

type binaryExpr struct {
	Op    string
	Left  expr
	Right expr
}

func (*binaryExpr) isExpr() {}

type callExpr struct {
	Callee expr
	Args   []expr
}

func (*callExpr) isExpr() {}

type indexExpr struct {
	Target expr
	Index  expr
}

func (*indexExpr) isExpr() {}

type fieldExpr struct {
	Target expr
	Name   string
}

func (*fieldExpr) isExpr() {}

type importRef struct {
	Alias string
	Name  string
}

type funcExpr struct {
	Params      []string
	Body        []*stmt
	Free        []string
	FreeImports []importRef
}

func (*funcExpr) isExpr() {}

type arrayExpr struct {
	Values []expr
}

func (*arrayExpr) isExpr() {}

type mapExpr struct {
	Entries []*mapEntry
}

func (*mapExpr) isExpr() {}

type mapEntry struct {
	Key   expr
	Value expr
}

type parser struct {
	lex *lexer.PeekingLexer
}

func (p *parser) expect(value string) error {
	token := p.lex.Next()
	if token.Value != value {
		return fmt.Errorf("%s: expected %q, got %q", token.Pos, value, token.Value)
	}

	return nil
}

func (p *parser) parseFile() (*file, error) {
	f := &file{}

	for p.lex.Peek().Value == "import" {
		imp, err := p.parseImport()
		if err != nil {
			return nil, err
		}

		f.Imports = append(f.Imports, imp)
	}

	for {
		token := p.lex.Peek()
		if token.EOF() {
			return f, nil
		}

		s, err := p.parseStmt()
		if err != nil {
			return nil, err
		}

		if s == nil {
			return nil, fmt.Errorf("%s: unexpected %q", token.Pos, token.Value)
		}

		f.Body = append(f.Body, s)
	}
}

func (p *parser) parseImport() (*importStmt, error) {
	if err := p.expect("import"); err != nil {
		return nil, err
	}

	pathToken := p.lex.Next()
	if pathToken.Type != stringToken {
		return nil, fmt.Errorf("%s: expected string", pathToken.Pos)
	}

	importPath, err := strconv.Unquote(pathToken.Value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", pathToken.Pos, err)
	}

	if err = p.expect("as"); err != nil {
		return nil, err
	}

	aliasToken := p.lex.Next()
	if aliasToken.Type != identToken {
		return nil, fmt.Errorf("%s: expected identifier", aliasToken.Pos)
	}

	if err = p.expect(";"); err != nil {
		return nil, err
	}

	return &importStmt{Path: importPath, Alias: aliasToken.Value}, nil
}

func (p *parser) parseStmt() (*stmt, error) {
	token := p.lex.Peek()
	if token.EOF() || token.Value == "}" {
		return nil, nil
	}

	switch token.Value {
	case "if":
		p.lex.Next()

		cond, err := p.parseExpr()
		if err != nil {
			return nil, err
		}

		then, err := p.parseBlock()
		if err != nil {
			return nil, err
		}

		node := &ifStmt{Cond: cond, Then: then}
		current := node

		for p.lex.Peek().Value == "else" {
			p.lex.Next()

			if p.lex.Peek().Value == "if" {
				p.lex.Next()

				cond, err = p.parseExpr()
				if err != nil {
					return nil, err
				}

				then, err = p.parseBlock()
				if err != nil {
					return nil, err
				}

				next := &ifStmt{Cond: cond, Then: then}
				current.Else = &elseBranch{If: next}
				current = next

				continue
			}

			block, err := p.parseBlock()
			if err != nil {
				return nil, err
			}

			current.Else = &elseBranch{Block: block}
			break
		}

		return &stmt{If: node}, nil
	case "for":
		p.lex.Next()

		first := p.lex.Next()
		if first.Type != identToken {
			return nil, fmt.Errorf("%s: expected identifier", first.Pos)
		}

		var second string

		if p.lex.Peek().Value == "," {
			p.lex.Next()

			token = p.lex.Next()
			if token.Type != identToken {
				return nil, fmt.Errorf("%s: expected identifier", token.Pos)
			}

			second = token.Value
		}

		if err := p.expect("in"); err != nil {
			return nil, err
		}

		iter, err := p.parseExpr()
		if err != nil {
			return nil, err
		}

		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}

		return &stmt{For: &forStmt{First: first.Value, Second: second, Iter: iter, Body: body}}, nil
	case "return":
		p.lex.Next()

		var value expr

		if p.lex.Peek().Value != ";" {
			parsed, err := p.parseExpr()
			if err != nil {
				return nil, err
			}

			value = parsed
		}

		if err := p.expect(";"); err != nil {
			return nil, err
		}

		return &stmt{Return: &returnStmt{Value: value}}, nil
	case "break":
		p.lex.Next()
		if err := p.expect(";"); err != nil {
			return nil, err
		}

		return &stmt{Break: true}, nil
	case "continue":
		p.lex.Next()
		if err := p.expect(";"); err != nil {
			return nil, err
		}

		return &stmt{Continue: true}, nil
	}

	checkpoint := p.lex.MakeCheckpoint()
	assign := false
	depth := 0

	for {
		token = p.lex.Next()
		if token.EOF() {
			return nil, fmt.Errorf("%s: unexpected EOF", token.Pos)
		}

		if depth == 0 && token.Value == "}" {
			p.lex.LoadCheckpoint(checkpoint)
			return nil, nil
		}

		switch token.Value {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case "=":
			if depth == 0 {
				assign = true
			}
		case ";":
			if depth == 0 {
				p.lex.LoadCheckpoint(checkpoint)

				if assign {
					assignment, err := p.parseAssignment()
					if err != nil {
						return nil, err
					}

					return &stmt{Assign: assignment}, nil
				}

				expression, err := p.parseExpr()
				if err != nil {
					return nil, err
				}

				if err = p.expect(";"); err != nil {
					return nil, err
				}

				return &stmt{Expr: expression}, nil
			}
		}
	}
}

func (p *parser) parseBlock() ([]*stmt, error) {
	if err := p.expect("{"); err != nil {
		return nil, err
	}

	var body []*stmt

	for {
		token := p.lex.Peek()
		if token.EOF() {
			return nil, fmt.Errorf("%s: unexpected EOF", token.Pos)
		}

		if token.Value == "}" {
			p.lex.Next()
			return body, nil
		}

		s, err := p.parseStmt()
		if err != nil {
			return nil, err
		}

		if s == nil {
			return nil, fmt.Errorf("%s: unexpected %q", token.Pos, token.Value)
		}

		body = append(body, s)
	}
}

func (p *parser) parseAssignment() (*assignStmt, error) {
	var targets []*target

	for {
		lvalue, err := p.parseTarget()
		if err != nil {
			return nil, err
		}

		targets = append(targets, lvalue)

		if p.lex.Peek().Value != "," {
			break
		}

		p.lex.Next()
	}

	if err := p.expect("="); err != nil {
		return nil, err
	}

	value, err := p.parseExpr()
	if err != nil {
		return nil, err
	}

	if err := p.expect(";"); err != nil {
		return nil, err
	}

	return &assignStmt{Targets: targets, Value: value}, nil
}

func (p *parser) parseTarget() (*target, error) {
	token := p.lex.Next()
	if token.Type != identToken {
		return nil, fmt.Errorf("%s: expected identifier", token.Pos)
	}

	node := &target{Root: token.Value}

	for {
		switch p.lex.Peek().Value {
		case "[":
			p.lex.Next()

			index, err := p.parseExpr()
			if err != nil {
				return nil, err
			}

			if err := p.expect("]"); err != nil {
				return nil, err
			}

			node.Ops = append(node.Ops, &targetOp{Index: index})
		case ".":
			p.lex.Next()

			field := p.lex.Next()
			if field.Type != identToken {
				return nil, fmt.Errorf("%s: expected identifier", field.Pos)
			}

			node.Ops = append(node.Ops, &targetOp{Field: field.Value})
		default:
			return node, nil
		}
	}
}

func (p *parser) parseExpr() (expr, error) {
	return p.parseBinary(1)
}

func (p *parser) parseBinary(minPrecedence int) (expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}

	for {
		op := p.lex.Peek().Value

		precedence := 0

		switch op {
		case "||":
			precedence = 1
		case "&&":
			precedence = 2
		case "==", "!=":
			precedence = 3
		case "+":
			precedence = 4
		}

		if precedence == 0 || precedence < minPrecedence {
			return left, nil
		}

		p.lex.Next()

		right, err := p.parseBinary(precedence + 1)
		if err != nil {
			return nil, err
		}

		left = &binaryExpr{Op: op, Left: left, Right: right}
	}
}

func (p *parser) parseUnary() (expr, error) {
	if p.lex.Peek().Value == "!" {
		p.lex.Next()

		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}

		return &unaryExpr{Op: "!", Value: value}, nil
	}

	return p.parsePostfix()
}

func (p *parser) parsePostfix() (expr, error) {
	current, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}

	for {
		switch p.lex.Peek().Value {
		case "(":
			p.lex.Next()

			var args []expr

			if p.lex.Peek().Value != ")" {
				for {
					arg, err := p.parseExpr()
					if err != nil {
						return nil, err
					}

					args = append(args, arg)

					if p.lex.Peek().Value != "," {
						break
					}

					p.lex.Next()

					if p.lex.Peek().Value == ")" {
						break
					}
				}
			}

			if err := p.expect(")"); err != nil {
				return nil, err
			}

			current = &callExpr{Callee: current, Args: args}
		case "[":
			p.lex.Next()

			index, err := p.parseExpr()
			if err != nil {
				return nil, err
			}

			if err = p.expect("]"); err != nil {
				return nil, err
			}

			current = &indexExpr{Target: current, Index: index}
		case ".":
			p.lex.Next()

			field := p.lex.Next()
			if field.Type != identToken {
				return nil, fmt.Errorf("%s: expected identifier", field.Pos)
			}

			current = &fieldExpr{Target: current, Name: field.Value}
		default:
			return current, nil
		}
	}
}

func (p *parser) parsePrimary() (expr, error) {
	token := p.lex.Next()

	switch token.Type {
	case numberToken:
		return &literalExpr{Kind: literalNumber, Value: token.Value}, nil
	case stringToken:
		value, err := strconv.Unquote(token.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", token.Pos, err)
		}

		return &literalExpr{Kind: literalString, Value: value}, nil
	case identToken:
		switch token.Value {
		case "null":
			return &literalExpr{Kind: literalNull}, nil
		case "true", "false":
			return &literalExpr{Kind: literalBool, Value: token.Value}, nil
		case "func":
			return p.parseFunc()
		default:
			return &identExpr{Name: token.Value}, nil
		}
	}

	switch token.Value {
	case "(":
		value, err := p.parseExpr()
		if err != nil {
			return nil, err
		}

		if err := p.expect(")"); err != nil {
			return nil, err
		}

		return value, nil
	case "[":
		return p.parseArray()
	case "{":
		return p.parseMap()
	}

	return nil, fmt.Errorf("%s: unexpected token %q", token.Pos, token.Value)
}

func (p *parser) parseFunc() (*funcExpr, error) {
	if err := p.expect("("); err != nil {
		return nil, err
	}

	var params []string

	if p.lex.Peek().Value != ")" {
		for {
			token := p.lex.Next()
			if token.Type != identToken {
				return nil, fmt.Errorf("%s: expected identifier", token.Pos)
			}

			params = append(params, token.Value)

			if p.lex.Peek().Value != "," {
				break
			}

			p.lex.Next()
		}
	}

	if err := p.expect(")"); err != nil {
		return nil, err
	}

	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}

	return &funcExpr{Params: params, Body: body}, nil
}

func (p *parser) parseArray() (*arrayExpr, error) {
	var values []expr

	if p.lex.Peek().Value != "]" {
		for {
			value, err := p.parseExpr()
			if err != nil {
				return nil, err
			}

			values = append(values, value)

			if p.lex.Peek().Value != "," {
				break
			}

			p.lex.Next()

			if p.lex.Peek().Value == "]" {
				break
			}
		}
	}

	if err := p.expect("]"); err != nil {
		return nil, err
	}

	return &arrayExpr{Values: values}, nil
}

func (p *parser) parseMap() (*mapExpr, error) {
	var entries []*mapEntry

	if p.lex.Peek().Value != "}" {
		for {
			key, err := p.parseExpr()
			if err != nil {
				return nil, err
			}

			if err := p.expect(":"); err != nil {
				return nil, err
			}

			value, err := p.parseExpr()
			if err != nil {
				return nil, err
			}

			entries = append(entries, &mapEntry{Key: key, Value: value})

			if p.lex.Peek().Value != "," {
				break
			}

			p.lex.Next()

			if p.lex.Peek().Value == "}" {
				break
			}
		}
	}

	if err := p.expect("}"); err != nil {
		return nil, err
	}

	return &mapExpr{Entries: entries}, nil
}

var languageLexer = lexer.MustSimple([]lexer.SimpleRule{
	{Name: "Comment", Pattern: `//[^\n]*`},
	{Name: "String", Pattern: `"(\\"|[^"\n])*"` + "|`[^`]*`"},
	{Name: "Number", Pattern: `\d+(\.\d+)?`},
	{Name: "Ident", Pattern: `[A-Za-z_][A-Za-z0-9_]*`},
	{Name: "Punct", Pattern: `==|!=|&&|\|\||[!+()\[\]{},;:.=]`},
	{Name: "whitespace", Pattern: `\s+`},
})

var (
	symbols         = languageLexer.Symbols()
	identToken      = symbols["Ident"]
	numberToken     = symbols["Number"]
	stringToken     = symbols["String"]
	commentToken    = symbols["Comment"]
	whitespaceToken = symbols["whitespace"]
)
