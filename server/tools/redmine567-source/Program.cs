using DNF115CN.Pvf;using System.Text.Json;
if(args.Length!=3)throw new ArgumentException("client-copy cache output");
SQLitePCL.Batteries_V2.Init();using var p=await PvfContentSource.OpenAsync(args[0],args[1]);
if(!string.Equals(p.Fingerprint,"cb5f026e199af1af3602ea362f4c43be6a293707293973f9f7d4890baf1f7cb4",StringComparison.OrdinalIgnoreCase))throw new InvalidDataException("wrong current source");
Directory.CreateDirectory(args[2]);
Dictionary<int,string> Index(string type){var r=p.Read("list/"+type+".lst");var d=new Dictionary<int,string>();for(int i=0;i+1<r.Count;i++)if(r[i].Kind==0&&r[i+1].Kind==6&&r[i+1].Text is string n){n=n.Replace('\\','/');if(!p.Contains(n))n=type+"/"+n;d[r[i].Bits]=n;}return d;}
void Write(string n,string f){var rows=p.Read(n);File.WriteAllText(Path.Combine(args[2],f+".json"),JsonSerializer.Serialize(rows.Select(x=>new{x.Kind,x.Bits,x.Text})));}
foreach(var name in new[]{"bleedingmine","bleedingmineclientscript","bleedingminerewardscript","bleedingmineuiscript"}){var n="contents/2025/bleedingmine/etc/"+name+".ctp";File.WriteAllText(Path.Combine(args[2],name+".json"),JsonSerializer.Serialize(p.ReadCompiledTable(n),new JsonSerializerOptions{WriteIndented=true}));}
var d=Index("dungeon");var m=Index("map");var items=Index("stackable");var maps=new HashSet<int>();
for(int id=100004314;id<=100004326;id++){Write(d[id],id+".dgn");bool inside=false;foreach(var t in p.Read(d[id])){if(t.Text=="[map specification]")inside=true;if(t.Text=="[/map specification]")inside=false;if(inside&&t.Kind==0&&m.ContainsKey(t.Bits)&&t.Bits>=100000000)maps.Add(t.Bits);}}
foreach(int id in maps.OrderBy(x=>x))Write(m[id],id+".map");
for(int id=10407390;id<=10407401;id++)Write(items[id],id+".stk");
for(int id=10406710;id<=10406752;id++)if(items.ContainsKey(id))Write(items[id],id+".stk");
foreach(int id in new[]{10406427,10406428,10406429,10407160,10407161,10407162,10407163,10407164,10407165,10407166,10407167,10407168,10407169,10407170,10407171})Write(items[id],id+".stk");
Console.WriteLine("Generated "+Directory.GetFiles(args[2]).Length+" locally verified files, map count "+maps.Count);
