#if CHECK
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Windows.Markup;
using System.Windows.Controls;
using System.Text;
using System.Threading;
using System.Windows;
using System.Windows.Media;
using System.Windows.Media.Imaging;

namespace EpicRoad {
    internal static class DafChecks {
        static void Assert(bool ok,string msg){if(!ok)throw new Exception("FAILED: "+msg);}
        static void Reject(Action f){try{f();}catch{return;}throw new Exception("FAILED: expected refusal");}
        static string Event(string kind,string extra=""){return "{\"kind\":\""+kind+"\",\"time\":\""+DateTimeOffset.UtcNow.AddSeconds(1).ToString("o")+"\""+extra+"}";}
        static void Append(string path,string row){File.AppendAllText(path,row+"\n",new UTF8Encoding(false));}
        static void Render(DafSettingsDialog d,string file){d.View.Measure(new Size(860,665));d.View.Arrange(new Rect(0,0,860,665));var c=(FrameworkElement)d.View.Content;c.Measure(new Size(845,625));c.Arrange(new Rect(0,0,845,625));c.UpdateLayout();var bmp=new RenderTargetBitmap(845,625,96,96,PixelFormats.Pbgra32);bmp.Render(c);var enc=new PngBitmapEncoder();enc.Frames.Add(BitmapFrame.Create(bmp));using(var f=File.Create(file))enc.Save(f);}
        internal static int Run(string root,string fixture){
            var scratch=Path.Combine(root,"tmp","daf-checks-"+Guid.NewGuid().ToString("N"));Directory.CreateDirectory(scratch);
            string cfg=Path.Combine(scratch,"settings.json");var s=DafSettings.Load(cfg);Assert(!s.Enabled&&s.Presets.Count==1,"default off, no fake active role");
            var p=s.Presets[0];p.Keys.Add(new DafKeyPlan{Key="S",Milliseconds=30,Roles=new List<int>{0}});p.Keys.Add(new DafKeyPlan{Key="X",Milliseconds=71,Roles=new List<int>{1003}});p.Keys.Add(new DafKeyPlan{Key="A",Milliseconds=10});
            var branch=new DafPresetPlan{Name="剑魂独立",Keys=new List<DafKeyPlan>{new DafKeyPlan{Key="F2",Milliseconds=999}}};s.Presets.Add(branch);s.Bind(1001,branch.Name);
            s.Save(cfg);s=DafSettings.Load(cfg);p=s.Find("默认方案");Assert(s.Matched(p,0,3).Select(x=>x.Key).SequenceEqual(new[]{"S","X","A"}),"exact career matching");Assert(s.Matched(p,0,null).Select(x=>x.Key).SequenceEqual(new[]{"S","A"}),"unknown growth denies specific key");Assert(s.Resolve(0,1).Name==branch.Name&&s.Resolve(1,null).Name==p.Name,"exact binding then fallback");Assert(p.Keys[1].Milliseconds==71,"roundtrip ms");
            Reject(()=>DafSettings.CleanKey("X|Y"));Reject(()=>DafSettings.CleanPreset("bad\nsection"));s.Enabled=true;Reject(()=>s.Save(cfg));s.Enabled=false;
            string ini=Path.Combine(scratch,"config.ini");DafRuntimeFiles.WriteIni(ini,p,p.Keys);string text=File.ReadAllText(ini);Assert(text.Contains("keys=S|X|A")&&text.Contains("AutoFireKeyIntervals=S:30|X:71|A:10")&&text.Contains("SettingOnSystemStart=0")&&text.Contains("ComboState=0"),"runtime configuration, no auto-start on system or auxiliary actions");
            var imported=DafRuntimeFiles.ImportIni(ini);Assert(imported.Count==1&&imported[0].Keys[1].Milliseconds==71,"old native INI roundtrip");
            string legacy=Path.Combine(scratch,"legacy.json");File.WriteAllText(legacy,"{\"DefaultPreset\":\"默认方案\",\"CareerPresets\":{\"2\":\"默认方案\"},\"KeyIntervals\":{\"默认方案\":{\"S\":42}},\"KeyRoles\":{\"默认方案\":{\"S\":[0,1001]}}}",new UTF8Encoding(false));DafLegacyPlan.Import(legacy,s);Assert(s.Find("默认方案").Keys[0].Milliseconds==42&&s.Find("默认方案").Keys[0].Roles.Contains(1001),"legacy per-key career JSON import");
            string log=Path.Combine(scratch,"events.jsonl");Append(log,Event("game_connected"));Append(log,Event("character_selected",",\"id\":99,\"profession\":0,\"growth\":3"));var observer=new DafRoleObserver();observer.Begin(log,DateTimeOffset.UtcNow);Assert(observer.Poll()&&observer.Current==null,"stale earlier log ignored");Append(log,Event("game_connected"));Append(log,Event("character_selected",",\"id\":1,\"profession\":0,\"growth\":3"));Assert(observer.Poll()&&observer.Current!=null&&observer.Current.Growth==3,"new actual branch");Append(log,Event("selector_return_finalized"));Assert(observer.Poll()&&observer.Current==null,"selector clears role");Append(log,Event("character_selected",",\"id\":2,\"profession\":2"));Assert(observer.Poll()&&observer.Current!=null&&!observer.Current.Growth.HasValue,"missing growth not guessed");File.AppendAllText(log,"{",new UTF8Encoding(false));Assert(!observer.Poll(),"partial log suppresses old role");File.AppendAllText(log,"invalid}\n",new UTF8Encoding(false));Assert(observer.Poll()&&observer.Current==null,"malformed event fails closed");Append(log,Event("game_connected"));Append(log,Event("character_selected",",\"id\":3,\"profession\":2,\"growth\":1"));Append(log,Event("game_disconnect_567"));Assert(observer.Poll()&&observer.Current==null,"disconnect clears role");
            string original=Environment.GetEnvironmentVariable("DNF_TEST_DAF_ORIGINAL"),runtime=Environment.GetEnvironmentVariable("DNF_TEST_DAF_RUNTIME");if(!string.IsNullOrEmpty(original)){Assert(DafRuntimeFiles.Hash(original)==DafRuntimeFiles.OriginalHash,"existing authorized original hash");Reject(()=>DafRuntimeFiles.RequirePerKeyRuntime(original));}if(!string.IsNullOrEmpty(runtime)){Assert(DafRuntimeFiles.Hash(runtime)==DafRuntimeFiles.PerKeyHash,"existing authorized per-key runtime hash");string exe=DafRuntimeFiles.Prepare(runtime,Path.Combine(scratch,"copy"),p,p.Keys);Assert(DafRuntimeFiles.Hash(exe)==DafRuntimeFiles.PerKeyHash&&DafRuntimeFiles.Hash(runtime)==DafRuntimeFiles.PerKeyHash,"authorized binary copied unchanged, not run");}
            if(!string.IsNullOrEmpty(fixture)){using(var native=new DafOwnedProcess()){native.StartOwned(fixture);Assert(native.Active,"inert fixture child managed");native.Stop();Thread.Sleep(300);Assert(!native.Active,"owned job shutdown");Assert(!LocalEngine.Running(fixture),"fixture exited with managed process tree");}}
            var application=new Application();Window owner;using(var resource=Assembly.GetExecutingAssembly().GetManifestResourceStream("Desktop.xaml"))owner=(Window)XamlReader.Load(resource);var dlg=new DafSettingsDialog(owner,s,null);string screenshot=Path.Combine(scratch,"daf-settings.png");Render(dlg,screenshot);Assert(new FileInfo(screenshot).Length>0,"offline WPF render");
            Console.WriteLine("PASS: DAF settings, exact/fallback career matching, persistence, disabled default, INI/legacy JSON import, local session observer, runtime hashes, owned lifecycle (if fixture supplied), offline UI");Console.WriteLine(screenshot);return 0;
        }
    }
}
#endif
