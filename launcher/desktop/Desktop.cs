using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Markup;
using System.Windows.Media;
using System.Windows.Shapes;
using System.Windows.Threading;
using Path = System.IO.Path;

namespace EpicRoad {
    internal sealed class Desktop {
        internal readonly Window View;
        readonly LocalEngine app;
        readonly DafManager daf;
        readonly bool existingSave;
        LocalProfile signed;
        bool busy, registering, launching;
        internal T Get<T>(string name) where T:class { return (T)View.FindName(name); }
        Button B(string id) {return Get<Button>(id);}
        TextBlock T(string id) {return Get<TextBlock>(id);}
        TextBox User {get {return Get<TextBox>("User");}}
        PasswordBox Secret {get {return Get<PasswordBox>("Secret");}}
        PasswordBox Confirm {get {return Get<PasswordBox>("Confirm");}}
        static Brush Ink(string hex) {return (Brush)new BrushConverter().ConvertFromString(hex);}
        readonly DispatcherTimer timer = new DispatcherTimer { Interval=TimeSpan.FromSeconds(2) };
        internal Desktop(LocalEngine app) {
            this.app=app;
            using (Stream s=Assembly.GetExecutingAssembly().GetManifestResourceStream("Desktop.xaml"))
                View=(Window)XamlReader.Load(s);
            daf=new DafManager(app,message=>Note(message));
            existingSave=File.Exists(app.Profiles.Database("default"));
            B("Legacy").Visibility=existingSave ? Visibility.Visible : Visibility.Collapsed;
            User.Text=string.IsNullOrEmpty(app.Prefs.account) ? (existingSave ? LocalProfiles.Original : "") : app.Prefs.account;
            User.TextChanged+=(s,e)=>Hint();
            B("Switch").Click+=(s,e)=> {
                if (signed!=null) {
                    daf.EndSession();
                    signed=null;
                    Form(false);
                    Note("已退出账号。服务端可独立运行，切换存档前请先停止服务端。");
                } else Form(!registering);
            };
            B("Legacy").Click+=(s,e)=>{
                User.Text=LocalProfiles.Original;
                Form(!app.Profiles.Exists(LocalProfiles.Original));
                Secret.Focus();
            };
            B("Submit").Click+=(s,e)=>SignIn();
            B("Refresh").Click+=(s,e)=>Update();
            B("Start").Click+=(s,e)=>ServerStart();
            B("Stop").Click+=(s,e)=>ServerStop();
            B("Game").Click+=(s,e)=>Client();
            B("RapidFire").Click+=(s,e)=>daf.Edit(View);
            B("GM").Click+=(s,e)=>Run("正在打开 GM 工具…",()=>{
                app.OpenGM(signed);return "GM 将在浏览器打开，发放前请核对账号和角色。";
            });
            B("Logs").Click+=(s,e)=>{var live=app.Live();Browse(live==null ? app.Logs : live.run);};
            B("Folder").Click+=(s,e)=>Browse(app.Root);
            B("Choose").Click+=(s,e)=>Choose();
            timer.Tick+=(s,e)=>Update();
            View.Closing+=(s,e)=> {
                if (busy) { e.Cancel=true; Note("正在处理，请稍后关闭。"); }
                else {timer.Stop();daf.Dispose();}
            };
            View.Loaded+=(s,e)=> {Fit();timer.Start();daf.Start(); if (User.Text.Length>0) Secret.Focus(); else User.Focus();};
            Form(User.Text.Length==0 || (User.Text==LocalProfiles.Original && !app.Profiles.Exists(LocalProfiles.Original)));
            Update();
        }
        void Fit() {
            var screen=SystemParameters.WorkArea;
            double scale=Math.Min(1,Math.Min((screen.Height-48)/588,(screen.Width-30)/910));
            if(scale<1) {
                ((Grid)View.Content).LayoutTransform=new ScaleTransform(scale,scale);
                View.Height=588*scale+36; View.Width=910*scale+14;
                View.Left=screen.Left+(screen.Width-View.Width)/2;
                View.Top=screen.Top+(screen.Height-View.Height)/2;
            }
        }
        void Browse(string dir) {
            try { Directory.CreateDirectory(dir);Process.Start(new ProcessStartInfo(dir){UseShellExecute=true}); }
            catch(Exception ex) { Note(ex.Message,true); }
        }
        bool Choose() {
            using(var d=new System.Windows.Forms.FolderBrowserDialog()) {
                d.Description="选择 DNF.exe 所在目录";
                d.ShowNewFolderButton=false;
                if(Directory.Exists(app.Prefs.client))d.SelectedPath=app.Prefs.client;
                if(d.ShowDialog()!=System.Windows.Forms.DialogResult.OK)return false;
                if(!File.Exists(Path.Combine(d.SelectedPath,"DNF.exe"))) {
                    Note("该目录没有 DNF.exe，请重新选择。",true); return false;
                }
                try {
                    app.Prefs.client=d.SelectedPath;app.Remember();Paths();
                    Note("已保存客户端目录。");
                    return true;
                }catch(Exception ex){Note(ex.Message,true);return false;}
            }
        }
        void Paths() {
            T("ClientPath").Text=string.IsNullOrWhiteSpace(app.Prefs.client) ? "尚未选择客户端目录" : app.Prefs.client;
            T("ClientPath").ToolTip=app.Prefs.client;
        }
        void Form(bool create) {
            registering=create;
            Get<StackPanel>("Form").Visibility=Visibility.Visible;
            Get<StackPanel>("Home").Visibility=Visibility.Collapsed;
            Get<StackPanel>("Extra").Visibility=create ? Visibility.Visible : Visibility.Collapsed;
            T("Heading").Text=create?"注册本地账号":"登录账号";
            B("Switch").Content=create?"已有账号，去登录":"注册账号";
            B("Submit").IsDefault=true;B("Game").IsDefault=false;
            Secret.Clear(); Confirm.Clear();
            Hint(); Note(create?"密码至少 6 位，只在本机校验。请勿使用其他平台的密码。":"本机账号使用独立存档。请使用注册时设置的密码。");
            Update();
        }
        void Hint() {
            bool original=existingSave && string.Equals(User.Text.Trim(),LocalProfiles.Original,StringComparison.OrdinalIgnoreCase);
            T("Hint").Text=registering ?
              (original?"此账号关联原有 56.7.15 存档。首次设置密码后即可继续使用原角色。换个账号名可新建独立存档。":"新账号将使用独立存档。账号支持汉字、字母、数字和下划线，最多 24 个字符。")
              :"登录后可启动本地游戏、切换客户端目录或管理当前账号的角色。";
            B("Submit").Content=registering?(original?"设置密码并登录":"注册并登录"):"登录";
        }
        async void SignIn() {
            if (busy) return;
            string name=User.Text, pass=Secret.Password, again=Confirm.Password;
            bool reg=registering;
            Secret.Clear(); Confirm.Clear();Lock(true);
            Note(reg?"正在创建本地账号…":"正在校验密码…");
            try {
                var p=await Task.Run(()=>reg?app.Profiles.Register(name,pass,again):app.Profiles.Login(name,pass));
                app.Profiles.Select(p);
                app.Prefs.account=p.name; app.Remember();
                Signed(p);
            } catch(Exception ex) {Note(ex.Message,true);Secret.Focus();}
            finally {Lock(false);}
        }
        internal void Signed(LocalProfile p) {
            signed=p;
            User.Text=p.name;
            T("Heading").Text="进入游戏";B("Switch").Content="切换账号";
            T("Identity").Text=p.name;
            T("SaveName").Text=(p.id=="default"?"原有存档":"独立存档")+"   ·   "+(File.Exists(app.Profiles.Database(p.id))?"已就绪":"首次启动时创建");
            T("SaveName").ToolTip=app.Profiles.Database(p.id);
            Get<StackPanel>("Form").Visibility=Visibility.Collapsed;
            Get<StackPanel>("Home").Visibility=Visibility.Visible;
            B("Submit").IsDefault=false;B("Game").IsDefault=true;
            Paths(); Note("登录成功。关闭启动器不会中断正在运行的服务。");Update();
        }
        void Lock(bool value) {
            busy=value;
            foreach(string id in new[]{"Switch","Submit","Choose","Legacy","User","Secret","Confirm"}) Get<Control>(id).IsEnabled=!busy;
            Update();
        }
        void Update() {
            try {
                var live=app.Live();
                bool on=live!=null;
                bool pending=!on && LocalEngine.Running(app.ServiceExe);
                bool same=on && signed!=null && Files.Same(live.database,app.Profiles.Database(signed.id));
                bool other=on && signed!=null && !same;
                T("Status").Text=on?"服务端已就绪":pending?"正在启动服务端":"服务端未启动";
                Get<Ellipse>("Lamp").Fill=Ink(on?"#85E5BC":pending?"#FFE3A4":"#9CB1C1");
                string label=on?(Files.Same(app.Profiles.Database("default"),live.database)?"原有存档":"独立存档"):"";
                T("ServiceText").Text=other?"当前服务使用其他账号的存档。请先停止服务端，再启动当前账号。":
                    on?("进程 "+live.pid+"   ·   "+label+(same?"   ·   "+signed.name:"")):
                    pending?"首次加载资料需要一些时间，请等待服务就绪。":signed==null?"登录账号后可启动服务端。":"可先启动服务端，或直接点击「启动客户端」。";
                B("Start").IsEnabled=!busy && !pending && !on && signed!=null;
                B("Stop").IsEnabled=!busy && on;
                B("Game").IsEnabled=!busy && !pending && !other && !launching && signed!=null;
                B("GM").IsEnabled=!busy && !pending && !other && signed!=null;
                B("RapidFire").IsEnabled=!busy && signed!=null;
                if (same) T("SaveName").Text=label+"   ·   已就绪";
            } catch(Exception ex) { Note(ex.Message,true); }
        }
        void Note(string msg,bool error=false){
            T("Message").Foreground=Ink(error?"#B24432":"#436661");T("Message").Text=msg;
        }
        async void Run(string msg,Func<string> action) {
            if(busy)return;
            Lock(true);Note(msg);
            try { Note(await Task.Run(action)); }
            catch(Exception ex) {Note(ex.Message,true);}
            finally {Lock(false);}
        }
        void ServerStart() {
            if (signed==null)return;
            string db=app.Profiles.Database(signed.id);
            Run("正在加载地图、道具和活动资料…",()=>{app.Start(db);return "服务端已就绪，可以启动客户端。";});
        }
        void ServerStop() {
            ServerInfo s=app.Live();
            if(s==null) {Update();return;}
            if(MessageBox.Show(View,"停止后，当前连接的游戏会下线。确定停止本地服务端吗？","停止服务端",MessageBoxButton.YesNo,MessageBoxImage.Question, MessageBoxResult.No)!=MessageBoxResult.Yes)return;
            daf.EndSession();
            Run("正在保存角色状态并关闭服务…",()=>{app.Stop(s);return "服务端已停止。";});
        }
        void Client() {
            if(signed==null)return;
            if((string.IsNullOrWhiteSpace(app.Prefs.client) || !File.Exists(Path.Combine(app.Prefs.client,"DNF.exe"))) && !Choose())return;
            Run("正在准备服务端与客户端…",()=>{
                Process process;
                try {
                    process=app.Play(signed,live=>View.Dispatcher.Invoke(new Action(()=>{
                        try {daf.Prepare(live,app.Prefs.client);}
                        catch(Exception ex){daf.EndSession();Note("连发会话未绑定："+ex.Message,true);}
                    })));
                    View.Dispatcher.Invoke(new Action(()=>daf.BindConsole(process.Id)));
                } catch {View.Dispatcher.Invoke(new Action(()=>daf.EndSession()));throw;}
                if(process.WaitForExit(1800)) {
                    View.Dispatcher.Invoke(new Action(()=>daf.EndSession()));
                    int rc=process.ExitCode; process.Dispose();
                    if(rc!=0)throw new InvalidOperationException("客户端启动失败，退出码 "+rc+"。请核对客户端目录和版本。");
                } else {
                    launching=true;
                    Task.Run(()=>{
                        process.WaitForExit(); int code=process.ExitCode; process.Dispose();
                        View.Dispatcher.BeginInvoke(new Action(()=>{
                            launching=false;
                            daf.EndSession();
                            if (code!=0) Note("客户端已退出，退出码 "+code+"。请核对版本与运行日志。",true);
                            Update();
                        }));
                    });
                }
                return "已调用客户端，请等待游戏窗口。";
            });
        }
    }
    internal static class Program {
        [STAThread] static int Main(string[] args) {
            try {
#if CHECK
                return Checks.Run(args);
#else
                using(var one=new Mutex(false,@"Local\EpicRoadLocalControl567")) {
                    if(!one.WaitOne(0)) {MessageBox.Show("启动器已运行，请从任务栏打开。","史诗之路");return 0;}
                    var ui=new Application();
                    return ui.Run(new Desktop(new LocalEngine(AppDomain.CurrentDomain.BaseDirectory)).View);
                }
#endif
            } catch(Exception ex) {
#if CHECK
                Console.Error.WriteLine(ex);return 1;
#else
                MessageBox.Show(ex.Message,"史诗之路",MessageBoxButton.OK,MessageBoxImage.Error);return 1;
#endif
            }
        }
    }
}
