using DNF115CN.Pvf;
using System.Text.Json;
// Arguments: authorized copied client directory; disposable cache; output directory.
if (args.Length != 3) throw new ArgumentException("client-copy cache output");
SQLitePCL.Batteries_V2.Init();
using var p = await PvfContentSource.OpenAsync(args[0], args[1]);
if (!string.Equals(p.Fingerprint,"cb5f026e199af1af3602ea362f4c43be6a293707293973f9f7d4890baf1f7cb4",StringComparison.OrdinalIgnoreCase)) throw new InvalidDataException("Wrong 56.7.15 source");
Directory.CreateDirectory(args[2]);
void Write(string source, string dest, bool compiled=false) {
 if (!p.Contains(source)) throw new InvalidDataException(source);
 string data=compiled?JsonSerializer.Serialize(p.ReadCompiledTable(source), new JsonSerializerOptions{WriteIndented=true}):JsonSerializer.Serialize(p.Read(source).Select(x=>new{x.Kind,x.Bits,x.Text}));
 File.WriteAllText(Path.Combine(args[2],dest+".json"),data);
}
Dictionary<int,string> Index(string type){
 var rows=p.Read("list/"+type+".lst");var result=new Dictionary<int,string>();
 for(int i=0;i+1<rows.Count;i++)if(rows[i].Kind==0&&rows[i+1].Kind==6&&rows[i+1].Text is string n)
 {n=n.Replace('\\','/');if(!p.Contains(n))n=type+"/"+n;result[rows[i].Bits]=n;}
 return result;
}
const string root="contents/2026/defianceofafterglow/etc/";
Write(root+"main.ctp","main",true);Write(root+"augment.ctp","augment",true);Write(root+"dungeonspecialkeyinfo.ctp","keys",true);
Write("etc/dungeonetc/antievilinfo.etc","fame");
var ds=Index("dungeon");var ms=Index("map");var st=Index("stackable");
for(int id=100005302;id<=100005313;id++)Write(ds[id],id+".dgn.raw");
for(int id=100017979;id<=100017990;id++)Write(ms[id],id+".map.raw");
foreach(int id in new[]{10424520,10424634})Write(st[id],id.ToString());
Console.WriteLine("Generated 30 exact local resources; server checks every byte against its pinned hashes.");
