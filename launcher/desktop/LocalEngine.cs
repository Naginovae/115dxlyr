using System;
using System.Collections;
using System.Collections.Generic;
using System.Diagnostics;
using System.Linq;
using System.Globalization;
using System.IO;
using System.Text;
using System.Threading;
using System.Net.NetworkInformation;

namespace EpicRoad {
    using Json = Dictionary<string,object>;
    internal sealed class ServerInfo {
        public int pid {get;set;}
        public string database {get;set;}
        public string run {get;set;}
    }
    internal sealed class Preferences {
        public string account {get;set;}
        public string client {get;set;}
    }
    internal sealed class LocalEngine {
        internal readonly string Root, Launcher, Server, Logs, ConfigPath, ServiceExe, PreferencesFile, Active;
        internal readonly LocalProfiles Profiles;
        internal readonly Preferences Prefs;
        internal string GameConsole { get {return Path.Combine(Launcher,@"bin\dnf-launcher-v0-console.exe");} }
        internal LocalEngine(string root) {
            Root = Path.GetFullPath(root);
            Launcher = Path.Combine(Root,"launcher");
            Server = Path.Combine(Root,"server");
            Logs = Path.Combine(Server,"logs");
            ServiceExe = Path.Combine(Server,@"bin\channelprobe-v5-cn567.exe");
            Active = Path.Combine(Logs,"cn567-active.json");
            ConfigPath = Path.Combine(Launcher,@"configs\launcher-cn567-local.json");
            Profiles = new LocalProfiles(Path.Combine(Launcher,@"data\cn-567-test"));
            PreferencesFile = Path.Combine(Profiles.Home,"desktop.json");
            try { Prefs=Files.Read<Preferences>(PreferencesFile); } catch { }
            if (Prefs==null) Prefs=new Preferences();
            if (string.IsNullOrWhiteSpace(Prefs.client) && File.Exists(ConfigPath)) {
                var json=Files.Read<Json>(ConfigPath);
                var dir=Convert.ToString(((Json)json["client"])["dir"]);
                if (!string.IsNullOrEmpty(dir)) Prefs.client=Path.GetFullPath(Path.Combine(Path.GetDirectoryName(ConfigPath),dir));
            }
        }
        internal void Remember() { Files.Save(PreferencesFile,Prefs); }
        static void Require(string path) {
            if (!File.Exists(path)) throw new FileNotFoundException("缺少文件  " + path);
        }
        internal static bool Matches(int pid,string exe) {
            try {
                using (Process p=Process.GetProcessById(pid)) return !p.HasExited && Files.Same(p.MainModule.FileName,exe);
            } catch { return false; }
        }
        internal static bool Running(string exe) {
            foreach (Process p in Process.GetProcessesByName(Path.GetFileNameWithoutExtension(exe))) {
                using (p) { if (Matches(p.Id,exe)) return true; }
            }
            return false;
        }
        internal ServerInfo Live() {
            if (!File.Exists(Active)) return null;
            try {
                ServerInfo s=Files.Read<ServerInfo>(Active);
                if (s!=null && Matches(s.pid,ServiceExe) && !string.IsNullOrEmpty(s.database) &&
                    Files.Same(Path.GetDirectoryName(s.run),Logs)) return s;
            } catch (IOException) {}
            return null;
        }
        internal bool ClientRunning() {
            return !string.IsNullOrWhiteSpace(Prefs.client) && Running(Path.Combine(Prefs.client,"DNF.exe"));
        }
        internal static string Argument(string s) {
            if (s.IndexOfAny(new char[]{'"','\n','\r','\0'})>=0) throw new InvalidDataException("路径或参数包含非法字符。");
            return "\""+s+new string('\\',s.Length-s.TrimEnd('\\').Length)+"\"";
        }
        internal static Process Spawn(string exe,string cwd,IEnumerable<string> args) {
            Require(exe);
            return Process.Start(new ProcessStartInfo(exe,string.Join(" ",args.Select(Argument))) {
                WorkingDirectory=cwd, UseShellExecute=false, CreateNoWindow=true
            });
        }
        internal IEnumerable<string> Arguments(string database,string run) {
            Require(ConfigPath);
            Json c = (Json)Files.Read<Json>(ConfigPath)["server"];
            string cfgDir=Path.GetDirectoryName(ConfigPath);
            string cfg=Path.GetFullPath(Path.Combine(cfgDir,(string)c["channelConfigSource"]));
            string fixture=Path.GetFullPath(Path.Combine(cfgDir,(string)c["scriptFixtureSource"]));
            Require(cfg);
            Require(fixture);
            if ((string)c["host"]!="127.0.0.1" || (int)c["channelPort"]!=49400 || (int)c["gamePort"]!=49401 || (int)c["channelPortBase"]!=47629 ||
                !Files.Same(Path.Combine(cfgDir,(string)c["exePath"]),ServiceExe))
                throw new InvalidDataException("需要配套的 56.7.15 本机服务配置。");
            var fields = new Dictionary<string,string> {
                {"{bindHost}","127.0.0.1"},{"{channelPort}","49400"},{"{gamePort}","49401"},{"{channelPortBase}","47629"},
                {"{databaseFile}",database},{"{runDir}",run},{"{channelConfig}",cfg},{"{scriptFixture}",fixture}
            };
            var list=((IEnumerable)c["args"]).Cast<string>().ToList();
            if (list.Count%2!=0 || !list.Contains("-events-567") || list.Count(x=>x=="-database")!=1) throw new InvalidDataException("新版服务端启动参数不完整。");
            for (int i=0;i<list.Count;i+=2) {
                string flag=list[i], val=list[i+1];
                if (flag=="-database") val=database;
                if (flag=="-out") val=run;
                if (flag=="-seconds") val="0";
                foreach (var kv in fields) val=val.Replace(kv.Key,kv.Value);
                if (val.Contains("{")) throw new InvalidDataException("无法识别服务配置项 "+flag);
                if (val.StartsWith("catalogs",StringComparison.Ordinal) || val.StartsWith("configs",StringComparison.Ordinal))
                    Require(Path.Combine(Server,val));
                yield return flag;
                yield return val;
            }
        }
        internal ServerInfo Start(string db) {
            ServerInfo other=Live();
            if (other!=null) {
                if (!Files.Same(db,other.database)) throw new InvalidOperationException("服务端正在使用另一个存档，请先停止服务端。");
                return other;
            }
            if (Running(ServiceExe)) throw new InvalidOperationException("已有服务端在启动，请等待就绪。");
            foreach (var ep in IPGlobalProperties.GetIPGlobalProperties().GetActiveTcpListeners()) {
                if (ep.Port==49400 || ep.Port==49401 || (ep.Port>=47629 && ep.Port<47659))
                    throw new InvalidOperationException("端口 "+ep.Port+" 被占用，请先关闭占用端口的服务。");
            }
            string run=Path.Combine(Logs,"cn567-hub-"+DateTime.Now.ToString("yyyyMMdd-HHmmss-fff", CultureInfo.InvariantCulture));
            Directory.CreateDirectory(run);
            Directory.CreateDirectory(Path.GetDirectoryName(db));
            using (var p=Spawn(ServiceExe,Server,Arguments(db,run))) {
                for (int i=0;i<480;i++) {
                    if (p.HasExited) throw new InvalidOperationException("服务端已退出，退出码 "+p.ExitCode+"。请查看日志目录。");
                    ServerInfo s=Live();
                    if (s!=null && s.pid==p.Id && Files.Same(s.database,db)) return s;
                    Thread.Sleep(250);
                }
                throw new TimeoutException("加载超过 120 秒，请查看服务端日志。");
            }
        }
        internal void Stop(ServerInfo s) {
            ServerInfo now=Live();
            if (s==null || now==null || now.pid!=s.pid || !Files.Same(now.run,s.run) || !Matches(s.pid,ServiceExe))
                throw new InvalidOperationException("服务进程已变化，请刷新状态。");
            using (var p=Process.GetProcessById(s.pid)) {
                File.WriteAllText(Path.Combine(now.run,"stop.request"),s.pid.ToString(CultureInfo.InvariantCulture),new UTF8Encoding(false));
                if (!p.WaitForExit(30000)) throw new TimeoutException("服务端仍在保存数据，请稍后查看状态。");
            }
        }
        internal string ClientConfig(LocalProfile profile,string db) {
            Require(ConfigPath);
            string dir=Prefs.client;
            if (string.IsNullOrWhiteSpace(dir) || !File.Exists(Path.Combine(dir,"DNF.exe")))
                throw new InvalidOperationException("请先选择含 DNF.exe 的 56.7.15 客户端目录。");
            Json c=Files.Read<Json>(ConfigPath);
            ((Json)c["client"])["dir"]=Path.GetFullPath(dir);
            ((Json)c["account"])["name"]=profile.name;
            var srv=(Json)c["server"];
            srv["databaseFile"]=db;
            srv["dataDir"]=Path.GetDirectoryName(db);
            srv["runDir"]=Path.Combine((string)srv["dataDir"],"run-permanent");
            srv["keepServerOnExit"]=true;
            string file=Path.Combine(Path.GetDirectoryName(ConfigPath),"desktop-567-session.json");
            Files.Save(file,c);
            return file;
        }
        internal Process Play(LocalProfile profile,Action<ServerInfo> beforeClient=null) {
            string db=Profiles.Database(profile.id);
            if (ClientRunning() || Running(GameConsole)) throw new InvalidOperationException("游戏已运行或正在启动。");
            string file=ClientConfig(profile,db);
            var service=Start(db);
            if(beforeClient!=null)beforeClient(service);
            return Spawn(GameConsole,Launcher,new[]{"--config",file,"--console","--no-dialog"});
        }
        internal void OpenGM(LocalProfile profile) {
            string db=Profiles.Database(profile.id);
            ServerInfo s=Live();
            if (s!=null && !Files.Same(s.database,db)) throw new InvalidOperationException("请先停止另一个账号的服务。");
            if (!File.Exists(db)) throw new InvalidOperationException("新账号需先启动服务端并创建角色。");
            Profiles.Select(profile);
            Spawn(Path.Combine(Root,"史诗之路GM.exe"),Root,new[]{"-open=true","-expect-save",db}).Dispose();
        }
    }
}
