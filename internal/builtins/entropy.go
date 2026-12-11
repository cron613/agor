package builtins
import ("fmt";"math";"agor/internal/vm")
func installEntropy(v *vm.VM){
 m:=vm.NewDict()
 for _,name:=range []string{"shannon","minimum","normalized","redundancy","collision"}{name:=name;m.Set(name,&vm.Builtin{Name:"entropy."+name,Fn:arity("entropy."+name,1,1,func(args []any)(any,error){
 var counts [256]uint64;var n uint64
 switch x:=args[0].(type){case string:n=uint64(len(x));for i:=0;i<len(x);i++{counts[x[i]]++};case *vm.List:for _,a:=range x.Snapshot(){b,ok:=a.(int64);if !ok||b<0||b>255{return nil,fmt.Errorf("entropy requires byte integers 0..255")};counts[b]++;n++};default:return nil,fmt.Errorf("entropy requires a string or byte list")}
 if n==0{return float64(0),nil}
 var h,maxp,squares float64
 for _,c:=range counts{if c==0{continue};p:=float64(c)/float64(n);h-=p*math.Log2(p);squares+=p*p;if p>maxp{maxp=p}}
 switch name{case "minimum":return -math.Log2(maxp),nil;case "normalized":return h/8,nil;case "redundancy":return 1-h/8,nil;case "collision":return -math.Log2(squares),nil};return h,nil
 })})}
 installEntropyDistributions(m)
 v.RegisterBuiltin("entropy",m)
}
