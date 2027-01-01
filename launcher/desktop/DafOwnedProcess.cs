using System;
using System.Diagnostics;
using System.Collections.Generic;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;

namespace EpicRoad {
    // Only the launcher's own verified DAF process tree. No game memory or
    // input hooks, no changes to external DAF instances or security controls.
    internal sealed class DafOwnedProcess:IDisposable {
        IntPtr job;Process root;
        internal bool Active {get {if(job==IntPtr.Zero)return false;IntPtr buf=Marshal.AllocHGlobal(8+32*IntPtr.Size);try{uint returned;if(QueryInformationJobObject(job,3,buf,(uint)(8+32*IntPtr.Size),out returned))return Marshal.ReadInt32(buf,0)>0;}finally{Marshal.FreeHGlobal(buf);}try{return root!=null&&!root.HasExited;}catch{return false;}}}
        internal static bool OtherDafRunning(){foreach(string name in new[]{"DAF连发工具","DNFAutoFire","DAF-upstream-ms-runtime"})foreach(var p in Process.GetProcessesByName(name))using(p){try{if(!p.HasExited)return true;}catch{}}return false;}
        internal void Start(string exe){DafRuntimeFiles.RequirePerKeyRuntime(exe);StartOwned(exe);}
        // The fixture smoke test may exercise lifetime using an inert local
        // process; this low-level helper is never called from game/UI routes.
        internal void StartOwned(string exe){
            Stop();if(!File.Exists(exe))throw new FileNotFoundException("运行程序不存在",exe);if(OtherDafRunning())throw new InvalidOperationException("已有其他DAF运行，请自行关闭；启动器不会结束外部实例");
            job=CreateJobObject(IntPtr.Zero,null);if(job==IntPtr.Zero)throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());
            var info=new ExtendedLimit{Basic=new BasicLimit{LimitFlags=0x2000}};
            if(!SetInformationJobObject(job,9,ref info,(uint)Marshal.SizeOf(typeof(ExtendedLimit)))){Stop();throw new InvalidOperationException("无法建立DAF子进程生命周期管理");}
            var si=new StartupInfo {cb=Marshal.SizeOf(typeof(StartupInfo)),dwFlags=1,wShowWindow=0};ProcessInfo pi;
            if(!CreateProcess(exe,new StringBuilder("\""+exe+"\""),IntPtr.Zero,IntPtr.Zero,false,4,IntPtr.Zero,Path.GetDirectoryName(exe),ref si,out pi)){Stop();throw new System.ComponentModel.Win32Exception(Marshal.GetLastWin32Error());}
            try{
                // Suspend only our new child long enough to bind it to the
                // job. Never open, suspend, inject or alter the game process.
                if(!AssignProcessToJobObject(job,pi.hProcess)){TerminateProcess(pi.hProcess,1);throw new InvalidOperationException("无法管理DAF子进程");}
                root=Process.GetProcessById((int)pi.dwProcessId);
                if(ResumeThread(pi.hThread)==uint.MaxValue)throw new InvalidOperationException("无法启动已核验DAF");
            }catch{Stop();throw;}finally{CloseHandle(pi.hThread);CloseHandle(pi.hProcess);}
        }
        // First request the owned AutoHotkey window's normal close, allowing
        // its own cleanup. The job is the bounded orphan-process fallback.
        internal void Stop(){
            try {
                if(job!=IntPtr.Zero){var owned=new HashSet<uint>();int size=8+128*IntPtr.Size;IntPtr buf=Marshal.AllocHGlobal(size);
                    try{uint returned;if(QueryInformationJobObject(job,3,buf,(uint)size,out returned)){int n=Math.Max(0,Math.Min(128,Marshal.ReadInt32(buf,4)));for(int i=0;i<n;i++){long pid=Marshal.ReadIntPtr(buf,8+i*IntPtr.Size).ToInt64();if(pid>0&&pid<=uint.MaxValue)owned.Add((uint)pid);}}}finally{Marshal.FreeHGlobal(buf);}
                    if(owned.Count>0){bool notified=false;EnumWindows((window,ignored)=>{uint pid;GetWindowThreadProcessId(window,out pid);if(owned.Contains(pid)){var title=new StringBuilder(128);GetClassName(window,title,title.Capacity);if(title.ToString().Equals("AutoHotkey",StringComparison.OrdinalIgnoreCase)){PostMessage(window,0x10,IntPtr.Zero,IntPtr.Zero);notified=true;}}return true;},IntPtr.Zero);if(notified&&root!=null)root.WaitForExit(150);}
                }
            }catch{}finally{if(job!=IntPtr.Zero){CloseHandle(job);job=IntPtr.Zero;}if(root!=null){try{root.Dispose();}catch{}root=null;}}
        }
        public void Dispose(){Stop();}
        [StructLayout(LayoutKind.Sequential)]struct BasicLimit{public long PerProcessUserTimeLimit,PerJobUserTimeLimit;public uint LimitFlags;public UIntPtr MinimumWorkingSetSize,MaximumWorkingSetSize;public uint ActiveProcessLimit;public UIntPtr Affinity;public uint PriorityClass,SchedulingClass;}
        [StructLayout(LayoutKind.Sequential)]struct IoCounters{public ulong ReadOperationCount,WriteOperationCount,OtherOperationCount,ReadTransferCount,WriteTransferCount,OtherTransferCount;}
        [StructLayout(LayoutKind.Sequential)]struct ExtendedLimit{public BasicLimit Basic;public IoCounters Io;public UIntPtr ProcessMemoryLimit,JobMemoryLimit,PeakProcessMemoryUsed,PeakJobMemoryUsed;}
        [StructLayout(LayoutKind.Sequential,CharSet=CharSet.Unicode)]struct StartupInfo{public int cb;public string lpReserved,lpDesktop,lpTitle;public int dwX,dwY,dwXSize,dwYSize,dwXCountChars,dwYCountChars,dwFillAttribute,dwFlags;public short wShowWindow,cbReserved2;public IntPtr lpReserved2,hStdInput,hStdOutput,hStdError;}
        [StructLayout(LayoutKind.Sequential)]struct ProcessInfo{public IntPtr hProcess,hThread;public uint dwProcessId,dwThreadId;}
        delegate bool EnumProc(IntPtr window,IntPtr ignored);
        [DllImport("user32.dll")]static extern bool EnumWindows(EnumProc callback,IntPtr ignored);
        [DllImport("user32.dll")]static extern uint GetWindowThreadProcessId(IntPtr h,out uint pid);
        [DllImport("user32.dll",CharSet=CharSet.Unicode)]static extern int GetClassName(IntPtr h,StringBuilder s,int count);
        [DllImport("user32.dll")]static extern bool PostMessage(IntPtr h,uint msg,IntPtr w,IntPtr l);
        [DllImport("kernel32.dll",CharSet=CharSet.Unicode,SetLastError=true)]static extern IntPtr CreateJobObject(IntPtr p,string name);
        [DllImport("kernel32.dll",SetLastError=true)]static extern bool SetInformationJobObject(IntPtr h,int cls,ref ExtendedLimit info,uint size);
        [DllImport("kernel32.dll",SetLastError=true)]static extern bool QueryInformationJobObject(IntPtr h,int cls,IntPtr buf,uint size,out uint returned);
        [DllImport("kernel32.dll",SetLastError=true)]static extern bool AssignProcessToJobObject(IntPtr h,IntPtr p);
        [DllImport("kernel32.dll",SetLastError=true)]static extern bool TerminateProcess(IntPtr h,uint code);
        [DllImport("kernel32.dll",SetLastError=true)]static extern uint ResumeThread(IntPtr h);
        [DllImport("kernel32.dll")]static extern bool CloseHandle(IntPtr h);
        [DllImport("kernel32.dll",EntryPoint="CreateProcessW",CharSet=CharSet.Unicode,SetLastError=true)]static extern bool CreateProcess(string app,StringBuilder cmd,IntPtr p,IntPtr t,bool inherit,uint flags,IntPtr env,string cwd,ref StartupInfo si,out ProcessInfo pi);
    }
}
