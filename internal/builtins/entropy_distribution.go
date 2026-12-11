package builtins
import ("fmt";"math";"agor/internal/vm")
func probabilityVector(v any)([]float64,error){
 l,ok:=v.(*vm.List);if !ok{return nil,fmt.Errorf("expected probability list")}
 a:=l.Snapshot();if len(a)==0{return nil,fmt.Errorf("empty probability distribution")}
 p:=make([]float64,len(a));sum:=0.0
 for i,x:=range a{n,e:=numberArg("entropy",x);if e!=nil||math.IsNaN(n)||math.IsInf(n,0)||n<0||n>1{return nil,fmt.Errorf("invalid probability")};p[i]=n;sum+=n}
 if math.Abs(sum-1)>1e-9{return nil,fmt.Errorf("probabilities must sum to one")}
 for i:=range p{p[i]/=sum};return p,nil
}
func distributionEntropy(p []float64)float64{h:=0.0;for _,x:=range p{if x>0{h-=x*math.Log2(x)}};return h}
func installEntropyDistributions(m *vm.Dict){
 add:=func(name string,n int,fn func([]any)(any,error)){m.Set(name,&vm.Builtin{Name:"entropy."+name,Fn:arity("entropy."+name,n,n,fn)})}
 add("distribution",1,func(a []any)(any,error){p,e:=probabilityVector(a[0]);if e!=nil{return nil,e};return distributionEntropy(p),nil})
 for _,name:=range []string{"cross","kl","js","total_variation"}{name:=name;add(name,2,func(a []any)(any,error){
 p,e:=probabilityVector(a[0]);if e!=nil{return nil,e};q,e:=probabilityVector(a[1]);if e!=nil{return nil,e};if len(p)!=len(q){return nil,fmt.Errorf("distribution lengths differ")}
 h:=0.0
 for i,x:=range p{y:=q[i];switch name{case "total_variation":h+=math.Abs(x-y)/2;case "js":z:=(x+y)/2;if x>0{h+=x*math.Log2(x/z)/2};if y>0{h+=y*math.Log2(y/z)/2};default:if x==0{continue};if y==0{return math.Inf(1),nil};if name=="cross"{h-=x*math.Log2(y)}else{h+=x*math.Log2(x/y)}}};return h,nil
 })}
 add("renyi",2,func(a []any)(any,error){p,e:=probabilityVector(a[0]);if e!=nil{return nil,e};alpha,e:=numberArg("entropy.renyi",a[1]);if e!=nil||math.IsNaN(alpha)||alpha<0{return nil,fmt.Errorf("invalid Renyi order")};if alpha==1{return distributionEntropy(p),nil};maxp:=0.0;for _,x:=range p{if x>maxp{maxp=x}};if math.IsInf(alpha,1){return -math.Log2(maxp),nil};if math.Abs(alpha-1)<1e-8{return distributionEntropy(p),nil};s:=0.0;for _,x:=range p{if x>0{s+=math.Pow(x/maxp,alpha)}};return (alpha*math.Log2(maxp)+math.Log2(s))/(1-alpha),nil})
 add("histogram",1,func(a []any)(any,error){var c [256]int64;switch x:=a[0].(type){case string:for i:=0;i<len(x);i++{c[x[i]]++};case *vm.List:for _,v:=range x.Snapshot(){b,ok:=v.(int64);if !ok||b<0||b>255{return nil,fmt.Errorf("invalid byte")};c[b]++};default:return nil,fmt.Errorf("expected string or byte list")};r:=make([]any,256);for i,x:=range c{r[i]=x};return &vm.List{Items:r},nil})
}
