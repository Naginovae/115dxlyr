using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;
using System.Web.Script.Serialization;

namespace EpicRoad {
    internal sealed class DafRoleContext {
        internal readonly long Id;internal readonly int Job;internal readonly int? Growth;
        internal DafRoleContext(long id,int job,int? growth){Id=id;Job=job;Growth=growth;}
        public override string ToString(){return DafCareers.Name(Growth.HasValue?DafCareers.Branch(Job,Growth.Value):Job)+(Growth.HasValue?"":"（仅职业大类已确认）");}
    }
    // Read only the newly launched local session's server log. No process
    // memory, client files, remote API, role guessing or credential access.
    internal sealed class DafRoleObserver {
        string path;long offset;DateTimeOffset since;bool connected;readonly List<byte> line=new List<byte>();
        readonly JavaScriptSerializer json=new JavaScriptSerializer{MaxJsonLength=1024*1024};
        internal DafRoleContext Current {get;private set;}
        internal void Begin(string file,DateTimeOffset started){Reset();if(!File.Exists(file))throw new IOException("未找到当前服务端会话日志");path=Path.GetFullPath(file);since=started;offset=new FileInfo(path).Length;}
        internal void Reset(){path=null;offset=0;connected=false;Current=null;line.Clear();}
        internal bool Poll(){
            if(path==null)return false;
            using(var f=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.ReadWrite|FileShare.Delete)){
                if(f.Length<offset){Reset();return false;}f.Seek(offset,SeekOrigin.Begin);
                byte[] data=new byte[65536];int limit=1048576,n;
                while(limit>0&&(n=f.Read(data,0,Math.Min(data.Length,limit)))>0){offset+=n;limit-=n;for(int i=0;i<n;i++){
                    byte b=data[i];if(b==10){Parse();line.Clear();}else if(b!=13){if(line.Count>=1024*1024){Reset();return false;}line.Add(b);}
                }}
                // Do not apply an earlier event while later session changes remain unread.
                return offset==f.Length && line.Count==0;
            }
        }
        void Parse(){
            if(line.Count==0)return;
            try{
                var d=json.Deserialize<Dictionary<string,object>>(new UTF8Encoding(false,true).GetString(line.ToArray()));object kind,time;
                DateTimeOffset at;if(d==null||!d.TryGetValue("kind",out kind)||!d.TryGetValue("time",out time)||!DateTimeOffset.TryParse(Regex.Replace(Convert.ToString(time,CultureInfo.InvariantCulture), @"(?<=\.)[0-9]{8,}(?=Z|[+-][0-9]{2}:[0-9]{2}$)",m=>m.Value.Substring(0,7)),CultureInfo.InvariantCulture,DateTimeStyles.AssumeUniversal,out at)||at<since)return;
                string k=Convert.ToString(kind,CultureInfo.InvariantCulture);
                if(k=="game_connected"){Current=null;connected=true;return;}
                if(k=="game_disconnect_567"||k=="game_disconnect"){Current=null;connected=false;return;}
                if(k=="character_list_sent"||k=="selector_return_finalized"){Current=null;return;}
                if(k!="character_selected"||!connected)return;
                object role,job,growth;long id;int profession,branch;
                if(!d.TryGetValue("id",out role)||!long.TryParse(Convert.ToString(role,CultureInfo.InvariantCulture),out id)||id<=0||!d.TryGetValue("profession",out job)||!int.TryParse(Convert.ToString(job,CultureInfo.InvariantCulture),out profession)||profession<0||profession>17){Current=null;return;}
                int? g=null;if(d.TryGetValue("growth",out growth)&&int.TryParse(Convert.ToString(growth,CultureInfo.InvariantCulture),out branch))g=DafCareers.KnownGrowth(profession,branch);
                Current=new DafRoleContext(id,profession,g);
            }catch{Current=null;connected=false;}
        }
    }
}
