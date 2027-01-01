using DNF115CN.Pvf;
using System.Security.Cryptography;
using System.Text.Json;
using System.Buffers.Binary;
using System.Text;
const string listPath="list/equipment.lst";
const string carrier="equipment/character/swordman/avatar/weapon/chn_equ_change_avatar_swordman_weapon_101600010.equ";
if(args.Length!=3)throw new ArgumentException("Usage: <client-directory> <new isolated output directory> <catalog source SHA256>");
string client=Path.GetFullPath(args[0]),dir=Path.GetFullPath(args[1]);
string sourcePath=Path.Combine(client,"Script.pvf"),output=Path.Combine(dir,"Script.weapon-alias567.pvf");
if(File.Exists(output)||Path.GetFullPath(sourcePath)==Path.GetFullPath(output))throw new IOException("Output must be new and separate");
const string abyssSource="8117A35655DAA55052B0640F0AF88C4672242E4B3F430DED148670E45135557D";
const string catalogSource="3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7";
if(args[2]!=catalogSource)throw new InvalidDataException("Current source catalog mismatch");
byte[] input=File.ReadAllBytes(sourcePath),exe=File.ReadAllBytes(Path.Combine(client,"DNF.exe")),sk=File.ReadAllBytes(Path.Combine(client,"sk.dat"));
long originalLength=input.LongLength;string originalHash=Convert.ToHexString(SHA256.HashData(input));
if(originalHash!=abyssSource)throw new InvalidDataException("PVF must be the verified Endkeeper return-town build");
using var archive=PvfArchive.OpenClient115Bytes(input,exe,sk,out var keys);
var endkeeper=archive.ReadRaw("contents/2026/endkeeperoforder/dungeon/endkeeperoforder.dgn");
byte[] canonical=Pvf115HashIndexBuilder.BuildCanonical(archive),originalIndex=input.AsSpan(checked(48+archive.FileCount*24),archive.Header.HashSize).ToArray();
Pvf115HashStreamResearch.TransformInPlace(canonical);Pvf115HashStreamResearch.TransformInPlace(originalIndex);
int terms=checked(4+archive.FileCount*8);
if(originalIndex.Length!=canonical.Length||BinaryPrimitives.ReadInt32LittleEndian(originalIndex)!=archive.FileCount||!originalIndex.AsSpan(terms).SequenceEqual(canonical.AsSpan(terms)))throw new InvalidDataException("Original layout unsupported");
var pairs=new Dictionary<ulong,int>();
for(int i=0;i<archive.FileCount;i++){ulong p=BinaryPrimitives.ReadUInt64LittleEndian(canonical.AsSpan(4+i*8,8));pairs[p]=pairs.GetValueOrDefault(p)+1;}
for(int i=0;i<archive.FileCount;i++){ulong p=BinaryPrimitives.ReadUInt64LittleEndian(originalIndex.AsSpan(4+i*8,8));if(!pairs.TryGetValue(p,out var count)||count<=0)throw new InvalidDataException("Original pair mismatch");if(count==1)pairs.Remove(p);else pairs[p]=count-1;}
if(pairs.Count!=0)throw new InvalidDataException("Original pair set incomplete");
Console.WriteLine("Original layout, complete pair multiset and sorted terms proven");
byte[] listRaw=archive.ReadRaw(listPath),carrierRaw=archive.ReadRaw(carrier);
var indexed=PvfTokens.List(PvfTokens.Decode(listRaw,archive.Strings));
var pool=new CeraShopPvfSync.UnicodeAppendPool(archive.Strings,listRaw,carrierRaw);
var ids=JsonSerializer.Deserialize<uint[]>(File.ReadAllText(Path.Combine(dir,"all-weapon-ids.json")))!;
uint[] first=[101010975,101040561,101040575];
var ordered=first.Concat(ids.Where(x=>!first.Contains(x)).Order()).Distinct().ToArray();
var definitions=new List<NativeAliasEntry>();var extraList=new List<PvfToken>();
var map=new Dictionary<uint,uint>();var seen=new Dictionary<string,uint>(StringComparer.Ordinal);
var omitted=new List<object>();var importedIds=new List<uint>();var jobCoverage=new Dictionary<string,int>();var sourcePathCache=new Dictionary<string,uint>(StringComparer.Ordinal);
var existingFolders=new Dictionary<string,int>(StringComparer.Ordinal);
var folderCandidates=new HashSet<string>(ordered.Where(id=>indexed.ContainsKey((int)id)).Select(id=>Folder(indexed[(int)id])),StringComparer.Ordinal);
for(int i=0;i<archive.FileCount;i++)
{
 var f=archive.GetItem(i);if(f.PathOffset<0)continue;
 string folder=archive.Strings.Resolve(f.PathOffset);
 if(folderCandidates.Contains(folder))existingFolders.TryAdd(folder,f.PathOffset);
 if(existingFolders.Count==folderCandidates.Count)break;
}
static string Folder(string path)
{
 var p=path.Split('/');
 string job=p.Length>3&&p[0]=="equipment"&&p[1]=="character"?p[2]:"common";
 if(job.Any(c=>!char.IsAsciiLetterOrDigit(c)&&c!='_'&&c!='-'))job="common";
 return "equipment/character/"+job+"/avatar/weapon";
}
static bool Tag(PvfToken t,string tag)=>t.Kind==3&&t.Text==tag;
static PvfToken T(string s)=>new(3,0,s);
static PvfToken S(string s)=>new(6,0,s);
static PvfToken I(int n)=>new(0,n);
static int Find(PvfToken[] a,string tag,int start=0)
{
 for(int n=start;n<a.Length;n++)if(Tag(a[n],tag))return n;
 throw new InvalidDataException("Missing "+tag);
}
static PvfToken[] Field(PvfToken[] a,string tag)
{
 int i=Find(a,tag),j=i+1;while(j<a.Length&&a[j].Kind!=3)j++;return a[i..j];
}
static (PvfToken[] Tokens,string Key) NativeAvatar(PvfToken[] source,string path)
{
 var ty=Field(source,"[equipment type]");
 if(ty.Length<2||ty[1].Text!="[weapon]")throw new InvalidDataException("Not an authored weapon");
 var result=new List<PvfToken>();result.AddRange(Field(source,"[name]"));
 result.AddRange([T("[grade]"),I(2),T("[attach type]"),S("[trade]")]);
 int jobsStart=Find(source,"[usable job]"),jobsEnd=Find(source,"[/usable job]",jobsStart+1);
 var jobTags=source[jobsStart..(jobsEnd+1)];result.AddRange(jobTags);
 result.AddRange([T("[minimum level]"),I(1)]);result.AddRange(Field(source,"[icon]"));
 result.AddRange([T("[equipment type]"),S("[weapon avatar]"),I(0),T("[move wav]"),S("SCRAP_TOUCH")]);
 PvfToken[] subtype=Field(source,"[sub type]");
 if(subtype.Length!=2||!subtype[1].IsInteger)throw new InvalidDataException("Unsupported subtype");
 var signature=new List<PvfToken>();signature.AddRange(jobTags);
 int written=0;var animationJobs=new Dictionary<string,string>();
 var explicitJobs=source.Select((t,index)=>(t,index)).Where(x=>Tag(x.t,"[animation job]")).Select(x=>x.index).ToArray();
 var variations=source.Select((t,index)=>(t,index)).Where(x=>Tag(x.t,"[variation]")).Select(x=>x.index).ToArray();
 if(explicitJobs.Length==0 && variations.Length==1 && jobTags.Length==3 && jobTags[1].Text is not null && jobTags[1].Text!="[all]") explicitJobs=[-1];
 foreach(int i in explicitJobs)
 {
  string job=(i<0?jobTags[1].Text:source[i+1].Text)??throw new InvalidDataException("Missing job");
  int from=i<0?variations[0]:i+2;
  if(from>=source.Length||!Tag(source[from],"[variation]"))throw new InvalidDataException("Missing job variation");
  int end=from+1;while(end<source.Length&&(source[end].Kind!=3||Tag(source[end],"[layer variation]")||Tag(source[end],"[equipment ani script]")))end++;
  if(!source[from..end].Any(x=>Tag(x,"[layer variation]")))throw new InvalidDataException("Missing visible layer references");
  string variant=JsonSerializer.Serialize(source[from..end].Select(t=>new {t.Kind,Value=t.Kind is 3 or 6 or 8 or 10?t.Text:t.Bits.ToString()}));
  if(animationJobs.TryGetValue(job,out string? previous)){if(previous==variant)continue;throw new InvalidDataException("Ambiguous repeated animation job");}animationJobs.Add(job,variant);
  var block=new List<PvfToken>{T("[expand ani]"),T("[animation job]"),S(job),T("[ani equiped type]"),S("weapon"),T("[ani order]"),I(2),T("[expand attack box]"),I(0),T("[expand ani sound]"),I(1)};
  block.AddRange(source[from..end]);block.AddRange(subtype);
  block.AddRange([T("[expand path]"),S(path[..(path.LastIndexOf('/')+1)]),T("[/expand ani]")]);
  result.AddRange(block);signature.AddRange(block);written++;
 }
 if(written==0)throw new InvalidDataException("Missing visible authored animation");
 result.AddRange([T("[avatar func filter]"),I(2),T("[fame table]"),S("weapon avatar"),I(1)]);
 string key=Convert.ToHexString(SHA256.HashData(JsonSerializer.SerializeToUtf8Bytes(signature.Select(t=>new {t.Kind,Value=t.Kind is 3 or 6 or 8 or 10?t.Text:t.Bits.ToString()}))));
 return(result.ToArray(),key);
}
(PvfToken[] Tokens,byte[] Raw,string Path) ResolveVisualSource(string path)
{
 var visited=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
 for(int n=0;n<12;n++){
  if(!visited.Add(path))throw new InvalidDataException("Cyclic imported equipment");
  byte[] raw=archive.ReadRaw(path);var ts=PvfTokens.Decode(raw,archive.Strings);
  if(ts.Any(t=>Tag(t,"[equipment type]")))return(ts,raw,path);
  var imports=ts.Select((t,i)=>(t,i)).Where(x=>Tag(x.t,"[import script]")).ToArray();
  if(imports.Length!=1 || ts.Any(t=>t.Kind==3 && t.Text is "[animation job]" or "[variation]" or "[layer variation]" or "[equipment ani script]" or "[sub type]" or "[usable job]"))throw new InvalidDataException("Missing [equipment type]");
  string target=ts[imports[0].i+1].Text??throw new InvalidDataException("Missing import path");
  target=target.Replace('\\','/').ToLowerInvariant();if(!target.StartsWith("equipment/"))target="equipment/"+target;
  if(!target.StartsWith("equipment/character/")||!target.EndsWith(".equ")||target.Contains(".."))throw new InvalidDataException("Unsupported import path");
  path=target;
 }
 throw new InvalidDataException("Import depth exceeded");
}
foreach(uint id in ordered)
{
 if(!indexed.TryGetValue((int)id,out string? path)){omitted.Add(new{id,reason="Missing equipment index"});continue;}
 try
 {
  if(!sourcePathCache.TryGetValue(path,out uint alias))
  {
   var resolved=ResolveVisualSource(path);byte[] raw=resolved.Raw;var source=resolved.Tokens;
   var native=NativeAvatar(source,resolved.Path);if(path!=resolved.Path)importedIds.Add(id);
   if(!seen.TryGetValue(native.Key,out alias))
   {
    int newId=checked(690100000+definitions.Count);
    if(indexed.ContainsKey(newId))throw new InvalidOperationException("Reserved visual id collision");
    string folder=Folder(path),name="dnflocal_skin_"+newId+".equ",newPath=folder+"/"+name;
    pool.IndexWitness(archive.Strings,raw);
    byte[] body=PvfScriptTokenEncoder.Encode(native.Tokens,pool.ResolveOrAppend);
    int nameOffset=pool.ResolveOrAppend(name);
    int folderOffset=existingFolders.TryGetValue(folder,out int found)?found:pool.ResolveOrAppend(folder);
    definitions.Add(new NativeAliasEntry(newPath,nameOffset,folderOffset,body));
    extraList.Add(I(newId));extraList.Add(S(newPath));
    alias=(uint)newId;seen.Add(native.Key,alias);
   }
   sourcePathCache.Add(path,alias);
  }
  map.Add(id,alias);
  jobCoverage[Folder(path)]=jobCoverage.GetValueOrDefault(Folder(path))+1;
 }
 catch(Exception e) when(e is InvalidDataException or FileNotFoundException or ArgumentException)
 {omitted.Add(new{id,path,reason=e.Message});}
}
if(!first.All(map.ContainsKey))throw new InvalidDataException("All three current tested weapon resources must be included");
File.WriteAllText(Path.Combine(dir,"avatar-catalog-expanded-report.json"),JsonSerializer.Serialize(new {mapped=map.Count,unique=definitions.Count,requested=ordered.Length,jobCoverage,importedIds,omitted}));
Console.WriteLine($"Prepared {map.Count}/{ordered.Length} weapon IDs into {definitions.Count} unique native animations; omitted {omitted.Count}");
byte[] suffix=PvfScriptTokenEncoder.Encode(extraList,pool.ResolveOrAppend);
byte[] listNew=new byte[listRaw.Length+suffix.Length];listRaw.CopyTo(listNew,0);suffix.CopyTo(listNew,listRaw.Length);
Console.WriteLine($"Token pool append {pool.AppendedBytes} bytes; list append {suffix.Length} bytes");
var baseRepack=Pvf115ExistingPathBatchWriter.RepackUnwrapped(input,new Dictionary<string,byte[]>{{listPath,listNew}},pool.ToAppendedBytes());
archive.Dispose();
byte[] current=NativeAliasBatchWriter.Append(baseRepack.UnwrappedArchive,definitions);
var budget=Pvf115PageBudget.Assess(originalLength,Math.Max(0L,current.LongLength-originalLength));
Console.WriteLine($"Original page remainder {budget.RemainingInOriginalPages}, output delta {current.LongLength-originalLength}");
if(!budget.ExistingPageCountSufficient||!budget.FinalGuardRegionComplete)throw new InvalidOperationException("Batch cannot fit original supported PVF pages; no file emitted");
Pvf115PageGuardCodec.EncryptGuards(current,keys.PageKeys);
using var verified=PvfArchive.OpenClient115Bytes((byte[])current.Clone(),exe,sk,out _);
var verifyList=PvfTokens.List(PvfTokens.Decode(verified.ReadRaw(listPath),verified.Strings));
foreach(var entry in indexed)if(!verifyList.TryGetValue(entry.Key,out string? p)||p!=entry.Value)throw new InvalidDataException("Original equipment list changed");
var expected=new Dictionary<string,byte[]>(definitions.Count,StringComparer.Ordinal);
foreach(var entry in definitions)expected.Add(entry.Path,entry.Payload);
foreach(uint alias in map.Values.Distinct())
{
 if(!verifyList.TryGetValue((int)alias,out string? p)||!expected.TryGetValue(p,out var body)||!verified.ReadRaw(p).AsSpan().SequenceEqual(body))
    throw new InvalidDataException("New visual resource failed native roundtrip");
}
if(!verified.ReadRaw(carrier).AsSpan().SequenceEqual(carrierRaw))throw new InvalidDataException("Original avatar altered");
if(!verified.ReadRaw("contents/2026/endkeeperoforder/dungeon/endkeeperoforder.dgn").AsSpan().SequenceEqual(endkeeper))throw new InvalidDataException("Endkeeper return patch altered");
File.WriteAllBytes(output,current);
using var digest=IncrementalHash.CreateHash(HashAlgorithmName.SHA256);
digest.AppendData(Encoding.UTF8.GetBytes("cn115-pvf-tokens-v2"));digest.AppendData(SHA256.HashData(current));digest.AppendData(SHA256.HashData(exe));digest.AppendData(SHA256.HashData(sk));
File.WriteAllText(Path.Combine(dir,"weapon-skin-alias-manifest567.json"),JsonSerializer.Serialize(new {version=1,source_pvf_sha256=originalHash.ToLowerInvariant(),catalog_source_sha256=catalogSource,client_pvf_sha256=Convert.ToHexString(SHA256.HashData(current)).ToLowerInvariant(),aliases=map}));
Console.WriteLine("All generated visual resources and original list mappings verified");
Console.WriteLine("Original "+originalHash);
Console.WriteLine("Output "+Convert.ToHexString(SHA256.HashData(current)));
