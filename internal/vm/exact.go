package vm
import("fmt";"math/big";"regexp";"agor/internal/bytecode")
type Exact struct{kind string;r *big.Rat;scale int}
var decimalPattern=regexp.MustCompile("^[+-]?[0-9]+([.][0-9]+)?$")
func makeFixed(a []any)(any,error){
 if len(a)!=2{return nil,fmt.Errorf("fixed expects decimal string and scale")}
 s,ok:=a[0].(string);n,ok2:=a[1].(int64)
 if !ok||!ok2||n<0||n>100||len(s)>1024||!decimalPattern.MatchString(s){return nil,fmt.Errorf("invalid fixed decimal")}
 r,ok:=new(big.Rat).SetString(s);if !ok{return nil,fmt.Errorf("invalid decimal")}
 return fixedResult(r,int(n))
}
func fixedResult(r *big.Rat,n int)(any,error){
 factor:=new(big.Int).Exp(big.NewInt(10),big.NewInt(int64(n)),nil)
 scaled:=new(big.Rat).Mul(r,new(big.Rat).SetInt(factor))
 if !scaled.IsInt(){return nil,fmt.Errorf("fixed result exceeds scale")}
 if scaled.Num().BitLen()>4096{return nil,fmt.Errorf("exact number too large")}
 return &Exact{"fixed",r,n},nil
}
func makeRational(a []any)(any,error){
 if len(a)!=2{return nil,fmt.Errorf("rational expects numerator and denominator")}
 n,ok:=a[0].(int64);d,ok2:=a[1].(int64);if !ok||!ok2||d==0{return nil,fmt.Errorf("invalid rational")}
 return &Exact{"rational",new(big.Rat).SetFrac(big.NewInt(n),big.NewInt(d)),0},nil
}
func(x *Exact)display()string{if x.kind=="fixed"{return x.r.FloatString(x.scale)};if x.r.IsInt(){return x.r.Num().String()};return x.r.RatString()}
func exactRat(v any)(*big.Rat,bool){switch x:=v.(type){case *Exact:return x.r,true;case int64:return new(big.Rat).SetInt64(x),true};return nil,false}
func exactArith(op bytecode.Op,a,b any)(any,error){
 x,ok:=exactRat(a);y,ok2:=exactRat(b);if !ok||!ok2{return nil,fmt.Errorf("exact arithmetic requires integer or exact operands")}
 r:=new(big.Rat)
 switch op{case bytecode.OpAdd:r.Add(x,y);case bytecode.OpSub:r.Sub(x,y);case bytecode.OpMul:r.Mul(x,y);case bytecode.OpDiv:if y.Sign()==0{return nil,fmt.Errorf("division by zero")};r.Quo(x,y);default:return nil,fmt.Errorf("unsupported exact operation")}
 if r.Num().BitLen()>4096||r.Denom().BitLen()>4096{return nil,fmt.Errorf("exact number too large")}
 scale:=0;fixed:=true
 for _,v:=range []any{a,b}{if e,ok:=v.(*Exact);ok{if e.kind!="fixed"{fixed=false};if e.scale>scale{scale=e.scale}}}
 if fixed&&op!=bytecode.OpDiv{return fixedResult(r,scale)}
 return &Exact{"rational",r,0},nil
}
