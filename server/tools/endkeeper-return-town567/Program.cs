using DNF115CN.Pvf;
using System.Security.Cryptography;

// Narrow source-backed local resource repair; never overwrites the input.
// The caller supplies their matching client executable, archive and sealed key.
if (args.Length != 2) throw new ArgumentException("Usage: EndkeeperReturnTown <client directory> <new Script.pvf path>");
const string target = "contents/2026/endkeeperoforder/dungeon/endkeeperoforder.dgn";
var client = Path.GetFullPath(args[0]);
var input = Path.Combine(client,"Script.pvf");
var output = Path.GetFullPath(args[1]);
if (StringComparer.OrdinalIgnoreCase.Equals(input, output) || File.Exists(output)) throw new IOException("Output must be a new file, not the source");
var original = File.ReadAllBytes(input);
var beforeHash = Convert.ToHexString(SHA256.HashData(original));
var exe = File.ReadAllBytes(Path.Combine(client,"DNF.exe"));
var sealedKeys = File.ReadAllBytes(Path.Combine(client,"sk.dat"));
using var pvf = PvfArchive.OpenClient115Bytes(original,exe,sealedKeys,out var keys);
var data = pvf.ReadRaw(target);
var tokens = PvfTokens.Decode(data,pvf.Strings);
if(data.Length != tokens.Length*5 || tokens.Length == 0) throw new InvalidDataException("Unexpected token layout");
var indices=Enumerable.Range(0,tokens.Length).Where(i=>tokens[i].Kind==3 && tokens[i].Text=="[disable exit]").ToArray();
if(indices.Length!=1 || indices[0]+1>=tokens.Length || tokens[indices[0]+1].Kind!=0 || tokens[indices[0]+1].Bits!=2) throw new InvalidDataException("Expected exactly one disable exit=2; no output produced");
var at=indices[0]*5;
var replacement=new byte[data.Length-10];
data.AsSpan(0,at).CopyTo(replacement);
data.AsSpan(at+10).CopyTo(replacement.AsSpan(at));
var intended=tokens.Where((_,i)=>i!=indices[0]&&i!=indices[0]+1).ToArray();
var checkTokens=PvfTokens.Decode(replacement,pvf.Strings);
if(!checkTokens.SequenceEqual(intended)) throw new InvalidDataException("Unexpected token change");
var result=Pvf115ExistingPathBatchWriter.RepackUnwrapped(original,new Dictionary<string,byte[]>{{target,replacement}});
if(result.ExistingFilesChanged!=1||result.ChunksChanged!=1||!result.OpaqueHashPreserved||result.AddedUnicodeBytes!=0) throw new InvalidDataException("Unrelated archive changes");
var patched=result.UnwrappedArchive;
var pageCount=(patched.LongLength+Pvf115Container.PageSize-1)/Pvf115Container.PageSize;
if(pageCount!=keys.PageKeyCount) throw new InvalidDataException("Changed page count; no output produced");
Pvf115PageGuardCodec.EncryptGuards(patched,keys.PageKeys);
var outputHash=Convert.ToHexString(SHA256.HashData(patched));
using(var stream=new FileStream(output,FileMode.CreateNew,FileAccess.Write,FileShare.None)) { stream.Write(patched); stream.Flush(true); }
// Independently reopen the on-disk candidate, with the original matching client and key.
using var reopened=PvfArchive.OpenClient115(output,Path.Combine(client,"DNF.exe"),Path.Combine(client,"sk.dat"));
if(reopened.FileCount!=pvf.FileCount || reopened.ChunkCount!=pvf.ChunkCount || !reopened.ReadRaw(target).AsSpan().SequenceEqual(replacement) || !PvfTokens.Decode(reopened.ReadRaw(target),reopened.Strings).SequenceEqual(intended)) throw new InvalidDataException("On-disk candidate verification failed");
Console.WriteLine($"PASS path={target}; tokens={tokens.Length}->{intended.Length}; files={pvf.FileCount}; chunks={pvf.ChunkCount}; touched=1; pages={pageCount}; sourceSHA={beforeHash}; outputSHA={outputHash}; oldBytes={result.OriginalBytes}; newBytes={result.OutputBytes}");
