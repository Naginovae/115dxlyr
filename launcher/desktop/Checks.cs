#if CHECK
using System;
using System.IO;
using System.Linq;
using System.Text;
using System.Diagnostics;
using System.Windows;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Collections.Generic;

namespace EpicRoad {
    internal static class Checks {
        static void Assert(bool yes,string what) { if (!yes) throw new Exception("FAILED: "+what); }
        static void MustFail(Action f) {
            try { f(); } catch(InvalidOperationException) {return;}
            throw new Exception("Expected refusal");
        }
        static void View(Desktop window,string file) {
            window.View.Measure(new Size(920,620));
            window.View.Arrange(new Rect(0,0,920,620));
            window.View.UpdateLayout();
            var content=(FrameworkElement)window.View.Content;
            content.Measure(new Size(904,580));content.Arrange(new Rect(0,0,904,580));content.UpdateLayout();
            var bmp=new RenderTargetBitmap(904,580,96,96,PixelFormats.Pbgra32);
            bmp.Render(content);
            var png=new PngBitmapEncoder();
            png.Frames.Add(BitmapFrame.Create(bmp));
            using(var fileStream=File.Create(file)) png.Save(fileStream);
        }
        internal static int Run(string[] args) {
            var root=Path.GetFullPath(args[0]);
            if(args.Length>=2&&args[1]=="--daf-only")return DafChecks.Run(root,args.Length>=3?args[2]:null);
            string scratch=Path.Combine(root,@"tmp\desktop567","trial-"+Guid.NewGuid().ToString("N"));
            var app=new LocalEngine(root);
            if(args.Length==3 && args[1]=="--fresh-install") {
                Assert(!Directory.Exists(app.Profiles.Home) && app.Live()==null && File.Exists(Path.Combine(root,".release-test")),"requires a clean test extraction");
                Assert(string.IsNullOrEmpty(app.Prefs.account) && string.IsNullOrEmpty(app.Prefs.client),"packaged preferences");
                var application=new Application();
                var fresh=new Desktop(app);
                Assert(fresh.Get<System.Windows.Controls.TextBox>("User").Text=="" &&
                    fresh.Get<System.Windows.Controls.StackPanel>("Extra").Visibility==Visibility.Visible &&
                    fresh.Get<System.Windows.Controls.Button>("Legacy").Visibility==Visibility.Collapsed,"new installation view");
                View(fresh,Path.Combine(root,"fresh.png"));
                string secret=Guid.NewGuid().ToString("N");
                var profile=app.Profiles.Register("试用_567",secret,secret);
                var login=app.Profiles.Login(profile.name,secret);
                app.Profiles.Select(login);
                app.Prefs.account=login.name; app.Prefs.client=Path.GetFullPath(args[2]); app.Remember();
                var saved=new LocalEngine(root);
                Assert(saved.Prefs.account==profile.name && saved.Prefs.client==app.Prefs.client,"preferences");
                Assert(new Desktop(saved).Get<System.Windows.Controls.StackPanel>("Extra").Visibility==Visibility.Collapsed,"next login");
                string database=saved.Profiles.Database(login.id);
                ServerInfo service=saved.Start(database);
                try {
                    Assert(Files.Same(service.database,database) && File.Exists(database),"missing new profile save");
                    Assert(saved.Start(database).pid==service.pid,"duplicate service");
                    string config=saved.ClientConfig(login,database);
                    Assert(!File.ReadAllText(config).Contains(secret),"unexpected password in configuration");
                    using(var child=LocalEngine.Spawn(saved.GameConsole,saved.Launcher,new[]{"--config",config,"--dry-run","--no-dialog"})){
                        Assert(child.WaitForExit(25000) && child.ExitCode==0,"packaged login preflight");
                    }
                    Console.WriteLine("PASS: fresh desktop, registration, login, service start, package preflight");
                } finally {saved.Stop(service);}
                Assert(saved.Live()==null,"service stopped");
                Console.WriteLine("PASS: graceful shutdown");
                return 0;
            }
            if(args.Length==2 && args[1]=="--lifecycle") {
                Assert(app.Live()==null,"requires idle test server");
                string db=Path.Combine(scratch,"独立 存档","characters.sqlite");
                ServerInfo online=app.Start(db);
                try {
                    Assert(online.pid>0 && Files.Same(online.database,db) && File.Exists(db),"new save");
                    Assert(app.Start(db).pid==online.pid,"duplicate start");
                    MustFail(()=>app.Start(app.Profiles.Database("default")));
                    Console.WriteLine("READY "+online.run+" | "+db);
                } finally { app.Stop(online); }
                Assert(app.Live()==null,"stop");
                Console.WriteLine("STOPPED");
                return 0;
            }
            Directory.CreateDirectory(scratch);
            var accounts = new LocalProfiles(scratch);
            string pw=Guid.NewGuid().ToString("N");
            LocalProfile a=accounts.Register(LocalProfiles.Original,pw,pw);
            MustFail(()=>accounts.Register("LOCAL_TEST01",pw,pw));
            MustFail(()=>accounts.Register("../bad",pw,pw));
            MustFail(()=>accounts.Login(a.name,"badpass"));
            Assert(accounts.Login("LOCAL_TEST01",pw).id=="default","old");
            LocalProfile b=accounts.Register("临时_01",pw,pw);
            Assert(accounts.Login(b.name,pw).id==b.id && b.id!=a.id,"new");
            accounts.Select(b);
            Assert(accounts.Database(b.id)!=accounts.Database(a.id),"save collision");
            foreach(string f in Directory.GetFiles(scratch,"*.json",SearchOption.AllDirectories)) Assert(!File.ReadAllText(f).Contains(pw),"plain text credentials");
            string[] start=app.Arguments(accounts.Database(b.id),scratch).ToArray();
            Assert(start[Array.IndexOf(start,"-database")+1]==accounts.Database(b.id) && start[Array.IndexOf(start,"-seconds")+1]=="0","launch plan");
            var ui = new Application();
            var w=new Desktop(app);
            string tmp=Path.Combine(root,@"tmp\desktop567");
            View(w,Path.Combine(tmp,"first.png"));
            w.Signed(a);
            View(w,Path.Combine(tmp,"home.png"));
            if (args.Length==2 && args[1]=="--dry-client") {
                string file=app.ClientConfig(a,app.Profiles.Database(a.id));
                using(var p=LocalEngine.Spawn(app.GameConsole,app.Launcher,new[]{"--config",file,"--dry-run","--no-dialog"})){
                    Assert(p.WaitForExit(20000) && p.ExitCode==0,"existing client launcher preflight");
                }
            }
            Console.WriteLine("PASS registration, duplicate, password, isolation, startup arguments, XAML screens");
            return 0;
        }
    }
}
#endif
