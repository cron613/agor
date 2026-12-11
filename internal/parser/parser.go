// Package parser builds an AST from a token stream using recursive descent
// with precedence climbing for expressions.
package parser

import (
	"fmt"
	"strconv"

	"agor/internal/ast"
	"agor/internal/lexer"
)

type Error struct {
	Line, Col int
	Msg       string
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d:%d: %s", e.Line, e.Col, e.Msg)
}

type Parser struct {
	toks []lexer.Token
	pos  int
}

// Parse tokenizes and parses Agor source into a *ast.Program.
func Parse(src string) (*ast.Program, error) {
	toks, err := lexer.Tokenize(src)
	if err != nil {
		return nil, err
	}
	p := &Parser{toks: toks}
	return p.parseProgram()
}

func (p *Parser) cur() lexer.Token         { return p.toks[p.pos] }
func (p *Parser) curType() lexer.TokenType { return p.toks[p.pos].Type }

func (p *Parser) advance() lexer.Token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *Parser) check(t lexer.TokenType) bool { return p.curType() == t }

func (p *Parser) accept(t lexer.TokenType) (lexer.Token, bool) {
	if p.check(t) {
		return p.advance(), true
	}
	return lexer.Token{}, false
}

func (p *Parser) expect(t lexer.TokenType) (lexer.Token, error) {
	if p.check(t) {
		return p.advance(), nil
	}
	c := p.cur()
	return lexer.Token{}, &Error{c.Line, c.Col, fmt.Sprintf("expected %v, got %v (%q)", t, c.Type, c.Literal)}
}

func (p *Parser) skipNewlines() {
	for p.check(lexer.NEWLINE) {
		p.advance()
	}
}

// ---- Program / blocks ----

func (p *Parser) parseProgram() (*ast.Program, error) {
	prog := &ast.Program{}
	p.skipNewlines()
	for !p.check(lexer.EOF) {
		stmt, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		prog.Statements = append(prog.Statements, stmt)
		p.skipNewlines()
	}
	return prog, nil
}

// block parses ':' NEWLINE INDENT stmt+ DEDENT. Errors here are the ones a
// beginner hits constantly (forgetting the ':', forgetting to indent), so
// they get plainer, more specific messages instead of a raw "expected X,
// got Y".
func (p *Parser) parseBlock() ([]ast.Stmt, error) {
	if !p.check(lexer.COLON) {
		c := p.cur()
		return nil, &Error{c.Line, c.Col, "이 줄 끝에 ':' 가 빠진 것 같아요 (예: \"if x:\")"}
	}
	p.advance()
	if !p.check(lexer.NEWLINE) {
		c := p.cur()
		return nil, &Error{c.Line, c.Col, "':' 다음에는 같은 줄에 코드를 쓰지 않고 줄바꿈해야 해요"}
	}
	p.advance()
	if !p.check(lexer.INDENT) {
		c := p.cur()
		return nil, &Error{c.Line, c.Col, "':' 다음 줄은 들여쓰기(스페이스 4칸 등)를 해야 해요"}
	}
	p.advance()
	var stmts []ast.Stmt
	for !p.check(lexer.DEDENT) && !p.check(lexer.EOF) {
		s, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		stmts = append(stmts, s)
		p.skipNewlines()
	}
	if _, err := p.expect(lexer.DEDENT); err != nil {
		return nil, err
	}
	return stmts, nil
}

// ---- Statements ----

func (p *Parser) parseStmt() (ast.Stmt, error) {
	switch p.curType() {
	case lexer.STATIC, lexer.DYNAMIC:
		return p.parseTypedDeclaration()
	case lexer.FUNC:
		return p.parseFuncDecl(false)
	case lexer.PROC:
		return p.parseProcDecl()
	case lexer.MEMO:
		memoTok := p.advance()
		if !p.check(lexer.FUNC) {
			return nil, &Error{memoTok.Line, memoTok.Col, "'memo' must be followed by a function declaration, e.g. memo func f(x):"}
		}
		return p.parseFuncDecl(true)
	case lexer.IF:
		return p.parseIf()
	case lexer.WHILE:
		return p.parseWhile()
	case lexer.FOR:
		return p.parseFor()
	case lexer.RETURN:
		return p.parseReturn()
	case lexer.BREAK:
		t := p.advance()
		if _, err := p.expect(lexer.NEWLINE); err != nil {
			return nil, err
		}
		return &ast.BreakStmt{Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.CONTINUE:
		t := p.advance()
		if _, err := p.expect(lexer.NEWLINE); err != nil {
			return nil, err
		}
		return &ast.ContinueStmt{Base: ast.NewBase(t.Line, t.Col)}, nil
	default:
		return p.parseSimpleStmt()
	}
}

func (p *Parser) parseFuncDecl(memo bool) (ast.Stmt, error) {
	return p.parseNamedFunction(memo, false)
}

func (p *Parser) parseProcDecl() (ast.Stmt, error) {
	return p.parseNamedFunction(false, true)
}

func (p *Parser) parseNamedFunction(memo, autoReturn bool) (ast.Stmt, error) {
	fn := p.advance() // FUNC or PROC
	name, err := p.expect(lexer.IDENT)
	if err != nil { return nil, err }
	if _, err := p.expect(lexer.LPAREN); err != nil { return nil, err }
	params, err := p.parseParameters()
	if err != nil { return nil, err }
	if _, err := p.expect(lexer.RPAREN); err != nil { return nil, err }
	body, err := p.parseBlock()
	if err != nil { return nil, err }
	return &ast.FuncDecl{Base: ast.NewBase(fn.Line, fn.Col), Name: name.Literal, Params: params, Body: body, Memo: memo, AutoReturn: autoReturn}, nil
}

func (p *Parser) parseLambdaParameters() ([]string, error) {
	var params []string
	if p.check(lexer.COLON) { return params, nil }
	for {
		id, err := p.expect(lexer.IDENT)
		if err != nil { return nil, err }
		params = append(params, id.Literal)
		if _, ok := p.accept(lexer.COMMA); !ok { break }
	}
	return params, nil
}

func (p *Parser) parseParameters() ([]string, error) {
	var params []string
	if p.check(lexer.RPAREN) { return params, nil }
	for {
		id, err := p.expect(lexer.IDENT)
		if err != nil { return nil, err }
		params = append(params, id.Literal)
		if _, ok := p.accept(lexer.COMMA); !ok { break }
	}
	return params, nil
}

func (p *Parser) parseIf() (ast.Stmt, error) {
	ifTok := p.advance() // IF
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	thenBody, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	stmt := &ast.IfStmt{Base: ast.NewBase(ifTok.Line, ifTok.Col), Cond: cond, Then: thenBody}
	for p.check(lexer.ELIF) {
		p.advance()
		c, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		b, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		stmt.Elifs = append(stmt.Elifs, ast.ElifClause{Cond: c, Body: b})
	}
	if p.check(lexer.ELSE) {
		p.advance()
		b, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		stmt.Else = b
	}
	return stmt, nil
}

func (p *Parser) parseWhile() (ast.Stmt, error) {
	whileTok := p.advance() // WHILE
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.WhileStmt{Base: ast.NewBase(whileTok.Line, whileTok.Col), Cond: cond, Body: body}, nil
}

func (p *Parser) parseFor() (ast.Stmt, error) {
	forTok := p.advance() // FOR
	id, err := p.expect(lexer.IDENT)
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.IN); err != nil {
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
	return &ast.ForStmt{Base: ast.NewBase(forTok.Line, forTok.Col), Var: id.Literal, Iter: iter, Body: body}, nil
}

func (p *Parser) parseReturn() (ast.Stmt, error) {
	retTok := p.advance() // RETURN
	if p.check(lexer.NEWLINE) {
		p.advance()
		return &ast.ReturnStmt{Base: ast.NewBase(retTok.Line, retTok.Col)}, nil
	}
	val, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.NEWLINE); err != nil {
		return nil, err
	}
	return &ast.ReturnStmt{Base: ast.NewBase(retTok.Line, retTok.Col), Value: val}, nil
}

func (p *Parser) parseSimpleStmt() (ast.Stmt, error) {
	tok := p.cur()
	x, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, ok := p.accept(lexer.ASSIGN); ok {
		switch x.(type) {
		case *ast.Ident, *ast.IndexExpr, *ast.AttrExpr:
		default:
			return nil, &Error{tok.Line, tok.Col, "invalid assignment target"}
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.NEWLINE); err != nil {
			return nil, err
		}
		return &ast.AssignStmt{Base: ast.NewBase(tok.Line, tok.Col), Target: x, Value: val}, nil
	}
	if _, err := p.expect(lexer.NEWLINE); err != nil {
		return nil, err
	}
	return &ast.ExprStmt{Base: ast.NewBase(tok.Line, tok.Col), X: x}, nil
}

// ---- Expressions (precedence climbing) ----

func (p *Parser) parseExpr() (ast.Expr, error) { return p.parseOr() }

func (p *Parser) parseOr() (ast.Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.check(lexer.OR) {
		t := p.advance()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: "or", Left: left, Right: right, Base: ast.NewBase(t.Line, t.Col)}
	}
	return left, nil
}

func (p *Parser) parseAnd() (ast.Expr, error) {
	left, err := p.parseNot()
	if err != nil {
		return nil, err
	}
	for p.check(lexer.AND) {
		t := p.advance()
		right, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: "and", Left: left, Right: right, Base: ast.NewBase(t.Line, t.Col)}
	}
	return left, nil
}

func (p *Parser) parseNot() (ast.Expr, error) {
	if p.check(lexer.NOT) {
		t := p.advance()
		x, err := p.parseNot()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{Op: "not", X: x, Base: ast.NewBase(t.Line, t.Col)}, nil
	}
	return p.parseComparison()
}

var cmpOps = map[lexer.TokenType]string{
	lexer.EQ: "==", lexer.NEQ: "!=", lexer.LT: "<", lexer.GT: ">", lexer.LE: "<=", lexer.GE: ">=",
}

func (p *Parser) parseComparison() (ast.Expr, error) {
	left, err := p.parseBitOr()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := cmpOps[p.curType()]
		if !ok {
			break
		}
		t := p.advance()
		right, err := p.parseBitOr()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Base: ast.NewBase(t.Line, t.Col)}
	}
	return left, nil
}

func (p *Parser) parseAdditive() (ast.Expr, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.check(lexer.PLUS) || p.check(lexer.MINUS) {
		t := p.advance()
		op := "+"
		if t.Type == lexer.MINUS {
			op = "-"
		}
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Base: ast.NewBase(t.Line, t.Col)}
	}
	return left, nil
}

func (p *Parser) parseMultiplicative() (ast.Expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.check(lexer.STAR) || p.check(lexer.SLASH) || p.check(lexer.PERCENT) {
		t := p.advance()
		op := map[lexer.TokenType]string{lexer.STAR: "*", lexer.SLASH: "/", lexer.PERCENT: "%"}[t.Type]
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Base: ast.NewBase(t.Line, t.Col)}
	}
	return left, nil
}

func (p *Parser) parseUnary() (ast.Expr, error) {
	if p.check(lexer.MINUS) || p.check(lexer.BITNOT) {
		t := p.advance()
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{Op: t.Literal, X: x, Base: ast.NewBase(t.Line, t.Col)}, nil
	}
	if p.check(lexer.SPAWN) {
		t := p.advance()
		x, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		call, ok := x.(*ast.CallExpr)
		if !ok {
			return nil, &Error{t.Line, t.Col, "'spawn' must be followed by a function call, e.g. spawn f(x)"}
		}
		return &ast.SpawnExpr{Call: call, Base: ast.NewBase(t.Line, t.Col)}, nil
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() (ast.Expr, error) {
	x, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.curType() {
		case lexer.LPAREN:
			t := p.advance()
			var args []ast.Expr
			if !p.check(lexer.RPAREN) {
				for {
					a, err := p.parseExpr()
					if err != nil {
						return nil, err
					}
					args = append(args, a)
					if _, ok := p.accept(lexer.COMMA); !ok {
						break
					}
				}
			}
			if _, err := p.expect(lexer.RPAREN); err != nil {
				return nil, err
			}
			x = &ast.CallExpr{Callee: x, Args: args, Base: ast.NewBase(t.Line, t.Col)}
		case lexer.LBRACKET:
			t := p.advance()
			idx, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(lexer.RBRACKET); err != nil {
				return nil, err
			}
			x = &ast.IndexExpr{X: x, Index: idx, Base: ast.NewBase(t.Line, t.Col)}
		case lexer.DOT:
			t := p.advance()
			// Some APIs name their members with words that are otherwise
			// reserved (the storage policy methods `static` and `dynamic`), so
			// after '.' a keyword is accepted as a member name as well.
			if !isMemberName(p.curType()) {
				_, err := p.expect(lexer.IDENT)
				return nil, err
			}
			name := p.advance()
			x = &ast.AttrExpr{X: x, Name: name.Literal, Base: ast.NewBase(t.Line, t.Col)}
		default:
			return x, nil
		}
	}
}

func (p *Parser) parsePrimary() (ast.Expr, error) {
	t := p.cur()
	switch t.Type {
	case lexer.INT:
		p.advance()
		v, err := parseIntegerLiteral(t.Literal)
		if err != nil {
			return nil, &Error{t.Line, t.Col, "invalid integer literal"}
		}
		return &ast.IntLit{Value: v, Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.FLOAT:
		p.advance()
		v, err := strconv.ParseFloat(t.Literal, 64)
		if err != nil {
			return nil, &Error{t.Line, t.Col, "invalid float literal"}
		}
		return &ast.FloatLit{Value: v, Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.STRING:
		p.advance()
		return &ast.StringLit{Value: t.Literal, Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.TRUE:
		p.advance()
		return &ast.BoolLit{Value: true, Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.FALSE:
		p.advance()
		return &ast.BoolLit{Value: false, Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.NONE:
		p.advance()
		return &ast.NoneLit{Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.IDENT:
		p.advance()
		return &ast.Ident{Name: t.Literal, Base: ast.NewBase(t.Line, t.Col)}, nil
	case lexer.LAMBDA:
		p.advance()
		params, err := p.parseLambdaParameters()
		if err != nil { return nil, err }
		if _, err := p.expect(lexer.COLON); err != nil { return nil, err }
		body, err := p.parseExpr()
		if err != nil { return nil, err }
		return &ast.LambdaExpr{Base: ast.NewBase(t.Line, t.Col), Params: params, Body: body}, nil
	case lexer.LPAREN:
		p.advance()
		x, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.RPAREN); err != nil {
			return nil, err
		}
		return x, nil
	case lexer.LBRACKET:
		p.advance()
		lit := &ast.ListLit{Base: ast.NewBase(t.Line, t.Col)}
		if !p.check(lexer.RBRACKET) {
			for {
				e, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				lit.Elements = append(lit.Elements, e)
				if _, ok := p.accept(lexer.COMMA); !ok {
					break
				}
			}
		}
		if _, err := p.expect(lexer.RBRACKET); err != nil {
			return nil, err
		}
		return lit, nil
	case lexer.LBRACE:
		p.advance()
		lit := &ast.DictLit{Base: ast.NewBase(t.Line, t.Col)}
		if !p.check(lexer.RBRACE) {
			for {
				k, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				if _, err := p.expect(lexer.COLON); err != nil {
					return nil, err
				}
				v, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				lit.Entries = append(lit.Entries, ast.DictEntry{Key: k, Value: v})
				if _, ok := p.accept(lexer.COMMA); !ok {
					break
				}
			}
		}
		if _, err := p.expect(lexer.RBRACE); err != nil {
			return nil, err
		}
		return lit, nil
	}
	return nil, &Error{t.Line, t.Col, fmt.Sprintf("unexpected token %v (%q)", t.Type, t.Literal)}
}

func (p *Parser) parseTypedDeclaration() (ast.Stmt,error) {
 t:=p.advance()
 id,err:=p.expect(lexer.IDENT); if err!=nil{return nil,err}
 typ:="any"
 if t.Type==lexer.STATIC {
  if _,err=p.expect(lexer.COLON);err!=nil{return nil,err}
  name,e:=p.expect(lexer.IDENT);if e!=nil{return nil,e};typ=name.Literal
  if typ=="vector" {if _,e=p.expect(lexer.LBRACKET);e!=nil{return nil,e}; elem,e:=p.expect(lexer.IDENT);if e!=nil{return nil,e};if _,e=p.expect(lexer.RBRACKET);e!=nil{return nil,e};typ="vector["+elem.Literal+"]"}
  switch typ {case "uncertain","lazy","buffer","tensor","fixed","rational","cell","adaptive","history","bounded_value","i8","i16","i32","i64","u8","u16","u32","vector[int]","vector[float]","int","float","bool","string","list","dict","function","proc","lambda","any": default:return nil,&Error{t.Line,t.Col,"unknown type "+typ}}
 }
 var value ast.Expr
 if p.check(lexer.NEWLINE) {
  value=&ast.Ident{Base:ast.NewBase(id.Line,id.Col),Name:id.Literal}
 } else {
  if _,err=p.expect(lexer.ASSIGN);err!=nil{return nil,err}
  value,err=p.parseExpr();if err!=nil{return nil,err}
 }
 if _,err=p.expect(lexer.NEWLINE);err!=nil{return nil,err}
 return &ast.AssignStmt{Base:ast.NewBase(t.Line,t.Col),Target:&ast.Ident{Base:ast.NewBase(id.Line,id.Col),Name:id.Literal},Value:value,DeclaredType:typ},nil
}

func (p *Parser) parseBitOr()(ast.Expr,error){return p.parseBitLevel(p.parseBitXor,lexer.BITOR)}
func (p *Parser) parseBitXor()(ast.Expr,error){return p.parseBitLevel(p.parseBitAnd,lexer.BITXOR)}
func (p *Parser) parseBitAnd()(ast.Expr,error){return p.parseBitLevel(p.parseShift,lexer.BITAND)}
func (p *Parser) parseShift()(ast.Expr,error){return p.parseBitLevel(p.parseAdditive,lexer.SHL,lexer.SHR)}
func (p *Parser) parseBitLevel(next func()(ast.Expr,error),ops ...lexer.TokenType)(ast.Expr,error){
 left,e:=next();if e!=nil{return nil,e}
 for {found:=false;for _,op:=range ops{if p.check(op){found=true;break}};if !found{return left,nil};t:=p.advance();right,e:=next();if e!=nil{return nil,e};left=&ast.BinaryExpr{Base:ast.NewBase(t.Line,t.Col),Op:t.Literal,Left:left,Right:right}}
}

// isMemberName reports whether tok can name an attribute after '.'. Identifiers
// and keywords both qualify, because keywords also serve as member names.
func isMemberName(tok lexer.TokenType) bool {
	return tok == lexer.IDENT || lexer.IsKeyword(tok)
}

func parseIntegerLiteral(s string)(int64,error){if len(s)>2&&s[0]=='0'{switch s[1]{case 'x','X','b','B','o','O':n,e:=strconv.ParseUint(s,0,64);return int64(n),e}};return strconv.ParseInt(s,10,64)}
