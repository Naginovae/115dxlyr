using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Text;

namespace EpicRoad {
    internal static class DafRuntimeFiles {
        internal const string OriginalHash="B74C94E057700317D2A44C121BED752C4BE62D921D33FA69C4F063151B965663";
        internal const string PerKeyHash="E8DB214DCB681E944BF7DD2C768A6F9D070B85A7D93CD619CCE2C4DB66BA333A";
        internal static string Hash(string path){if(string.IsNullOrWhiteSpace(path)||!File.Exists(path))throw new FileNotFoundException("请选择已有授权DAF运行文件",path);using(var sha=SHA256.Create())using(var f=File.OpenRead(path))return BitConverter.ToString(sha.ComputeHash(f)).Replace("-","");}
        internal static string Describe(string path){if(string.IsNullOrWhiteSpace(path))return "未配置运行文件";try{var h=Hash(path);if(h==PerKeyHash)return "已核验旧自修版逐键间隔运行体";if(h==OriginalHash)return "已核验旧原版界面程序（不保证逐键间隔）";return "未知程序，禁止由启动器运行";}catch(Exception e){return e.Message;}}
        internal static void RequirePerKeyRuntime(string source){if(Hash(source)!=PerKeyHash)throw new InvalidOperationException("需要旧自修版已核验的逐键间隔DAF运行体；原版界面程序不能保证每键ms设置生效。不下载或替换程序。");}
        internal static string Prepare(string source,string dir,DafPresetPlan preset,List<DafKeyPlan> keys){
            RequirePerKeyRuntime(source);Directory.CreateDirectory(dir);string exe=Path.Combine(dir,"DNFAutoFire.exe");
            if(Files.Same(exe,source))throw new InvalidOperationException("运行副本不能作为原始文件");
            if(File.Exists(exe)){if(Hash(exe)!=PerKeyHash)throw new InvalidDataException("运行目录存在未知程序，未覆盖");}
            else{string temp=exe+"."+Guid.NewGuid().ToString("N")+".tmp";try{File.Copy(source,temp);RequirePerKeyRuntime(temp);File.Move(temp,exe);}finally{if(File.Exists(temp))File.Delete(temp);}}
            WriteIni(Path.Combine(dir,"config.ini"),preset,keys);return exe;
        }
        internal static void WriteIni(string path,DafPresetPlan preset,List<DafKeyPlan> keys){
            string name=DafSettings.CleanPreset(preset.Name);if(keys.Count==0)throw new InvalidOperationException("当前职业没有匹配按键");var seen=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            foreach(var k in keys)if(!seen.Add(DafSettings.CleanKey(k.Key))||k.Milliseconds<10||k.Milliseconds>999)throw new InvalidDataException("无效运行按键");
            // Known old authorized runtime format. Only key repetition; no auxiliary actions, startup tasks or custom scripts.
            var lines=new[]{"[设置]","LastPreset="+name,"SettingAutoStart=1","SettingOnSystemStart=0","SettingBlockWin=0","AutoPresetsEnabled=0","AutoFireIntervalMs=30","[预设:"+name+"]","keys="+string.Join("|",keys.Select(k=>k.Key)),"AutoFireKeyIntervals="+string.Join("|",keys.Select(k=>k.Key+":"+k.Milliseconds.ToString(CultureInfo.InvariantCulture))),"YuanDiAttackState=0","LvRenState=0","ZhanFaState=0","JianZongState=0","GuanYuState=0","PetSkillState=0","XiuLuoState=0","AutoRunState=0","ComboState=0","AutoFireKeyDelays="};
            Directory.CreateDirectory(Path.GetDirectoryName(path));string temp=path+"."+Guid.NewGuid().ToString("N")+".tmp";try{File.WriteAllLines(temp,lines,Encoding.Unicode);if(File.Exists(path))File.Replace(temp,path,null);else File.Move(temp,path);}finally{if(File.Exists(temp))File.Delete(temp);}
        }
        internal static List<DafPresetPlan> ImportIni(string path){
            var result=new List<DafPresetPlan>();DafPresetPlan current=null;var values=new Dictionary<string,int>(StringComparer.OrdinalIgnoreCase);
            Action flush=()=>{if(current!=null){foreach(var k in current.Keys)if(values.ContainsKey(k.Key))k.Milliseconds=values[k.Key];result.Add(current);}current=null;values.Clear();};
            const string msPrefix="AutoFireKeyIntervals=";
            foreach(var raw in File.ReadAllLines(path)){string line=raw.Trim();if(line.StartsWith("[")&&line.EndsWith("]")){flush();if(line.StartsWith("[预设:",StringComparison.Ordinal)&&line.IndexOf(".Combo.",StringComparison.OrdinalIgnoreCase)<0)current=new DafPresetPlan{Name=DafSettings.CleanPreset(line.Substring(4,line.Length-5))};continue;}if(current==null)continue;
                if(line.StartsWith("keys=",StringComparison.OrdinalIgnoreCase))foreach(var k in line.Substring(5).Split(new[]{'|'},StringSplitOptions.RemoveEmptyEntries))current.Keys.Add(new DafKeyPlan{Key=DafSettings.CleanKey(k)});
                if(line.StartsWith(msPrefix,StringComparison.OrdinalIgnoreCase))foreach(var x in line.Substring(msPrefix.Length).Split(new[]{'|'},StringSplitOptions.RemoveEmptyEntries)){var pair=x.Split(':');int ms;if(pair.Length!=2||!int.TryParse(pair[1],out ms)||ms<10||ms>999)throw new InvalidDataException("旧DAF逐键间隔无效");values[DafSettings.CleanKey(pair[0])]=ms;}}
            flush();if(result.Count==0)throw new InvalidDataException("未找到旧DAF方案");return result;
        }
    }
}
