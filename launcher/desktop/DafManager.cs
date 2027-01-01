using System;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using System.Windows;
using System.Windows.Threading;

namespace EpicRoad {
    internal sealed class DafManager:IDisposable {
        readonly LocalEngine app;readonly Action<string> report;readonly DafOwnedProcess native=new DafOwnedProcess();readonly DafRoleObserver observer=new DafRoleObserver();
        readonly DispatcherTimer timer=new DispatcherTimer{Interval=TimeSpan.FromMilliseconds(350)};
        readonly string settingsFile,runtimeDir;
        DafSettings settings;string run,gameExe,signature="",lastError="";int consolePid;DateTimeOffset launched;bool editing,disposed;DateTime nextAttempt;
        internal DafManager(LocalEngine app,Action<string> report){this.app=app;this.report=report;var dir=Path.Combine(app.Profiles.Home,"daf-local");settingsFile=Path.Combine(dir,"settings.json");runtimeDir=Path.Combine(dir,"runtime");try{settings=DafSettings.Load(settingsFile);}catch(Exception e){settings=new DafSettings();lastError="连发配置读取失败，保持关闭："+e.Message;}timer.Tick+=(s,e)=>Tick();}
        internal void Start(){timer.Start();if(lastError!="")report(lastError);}
        internal void Prepare(ServerInfo live,string client){EndSession();if(live==null||!Directory.Exists(live.run)||string.IsNullOrWhiteSpace(client))return;run=Path.GetFullPath(live.run);gameExe=Path.GetFullPath(Path.Combine(client,"DNF.exe"));launched=DateTimeOffset.UtcNow;observer.Begin(Path.Combine(run,"events.jsonl"),launched);}
        internal void BindConsole(int pid){consolePid=pid;}
        internal void EndSession(){native.Stop();signature="";run=null;gameExe=null;consolePid=0;observer.Reset();}
        void Stop(){native.Stop();signature="";}
        bool GameForeground(){uint pid;GetWindowThreadProcessId(GetForegroundWindow(),out pid);if(pid==0||pid>int.MaxValue||!LocalEngine.Matches((int)pid,gameExe))return false;
            try{using(var p=Process.GetProcessById((int)pid))return p.StartTime.ToUniversalTime()>=launched.UtcDateTime.AddSeconds(-1);}catch{return false;}}
        void Tick(){
            if(disposed||editing||run==null||consolePid==0){Stop();return;}
            try{
                var live=app.Live();if(live==null||!Files.Same(live.run,run)||!LocalEngine.Matches(consolePid,app.GameConsole)){EndSession();return;}
                bool caught=observer.Poll();var role=observer.Current;
                if(!settings.Enabled||!caught||role==null||!GameForeground()){Stop();return;}
                var preset=settings.Resolve(role.Job,role.Growth);var keys=settings.Matched(preset,role.Job,role.Growth);
                if(keys.Count==0){Stop();return;}
                string next=role.Id+"|"+role.Job+"|"+role.Growth+"|"+preset.Name+"|"+string.Join("|",keys.Select(k=>k.Key+":"+k.Milliseconds));
                if(native.Active&&signature==next)return;
                Stop();if(DateTime.UtcNow<nextAttempt)return;nextAttempt=DateTime.UtcNow.AddSeconds(2);
                var path=DafRuntimeFiles.Prepare(settings.RuntimePath,runtimeDir,preset,keys);
                if(!GameForeground()||observer.Current!=role)return;
                native.Start(path);signature=next;lastError="";
            }catch(Exception e){Stop();if(lastError!=e.Message){lastError=e.Message;report("连发："+e.Message);}}
        }
        internal void Edit(Window owner){
            editing=true;Stop();try{var dialog=new DafSettingsDialog(owner,settings.Clone(),observer.Current);if(dialog.View.ShowDialog()==true){dialog.Plan.Save(settingsFile);settings=dialog.Plan;lastError="";report(settings.Enabled?"连发方案已保存，将在本地游戏前台按确认职业生效。":"连发已关闭，方案仍保留。");}}
            catch(Exception e){report("连发："+e.Message);}finally{editing=false;nextAttempt=DateTime.MinValue;}
        }
        public void Dispose(){if(disposed)return;disposed=true;timer.Stop();EndSession();native.Dispose();}
        [DllImport("user32.dll")]static extern IntPtr GetForegroundWindow();
        [DllImport("user32.dll")]static extern uint GetWindowThreadProcessId(IntPtr h,out uint pid);
    }
}
