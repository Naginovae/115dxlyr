using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Text.RegularExpressions;
using System.Web.Script.Serialization;

namespace EpicRoad {
    internal sealed class DafCareer {
        public readonly int Id, Job; public readonly int? Growth; public readonly string Name;
        internal DafCareer(int id,int job,int? growth,string name){Id=id;Job=job;Growth=growth;Name=name;}
        public override string ToString(){return Name;}
    }
    // Same base/branch identifiers as the former authorized DAF plan.
    internal static class DafCareers {
        internal static readonly DafCareer[] Entries={
            new DafCareer(0,0,null,"鬼剑士（男）（全分支）"),
            new DafCareer(1,1,null,"格斗家（女）（全分支）"),
            new DafCareer(2,2,null,"神枪手（男）（全分支）"),
            new DafCareer(3,3,null,"魔法师（女）（全分支）"),
            new DafCareer(4,4,null,"圣职者（男）（全分支）"),
            new DafCareer(5,5,null,"神枪手（女）（全分支）"),
            new DafCareer(6,6,null,"暗夜使者（全分支）"),
            new DafCareer(7,7,null,"格斗家（男）（全分支）"),
            new DafCareer(8,8,null,"魔法师（男）（全分支）"),
            new DafCareer(9,9,null,"黑暗武士（全分支）"),
            new DafCareer(10,10,null,"缔造者（全分支）"),
            new DafCareer(11,11,null,"鬼剑士（女）（全分支）"),
            new DafCareer(12,12,null,"守护者（全分支）"),
            new DafCareer(13,13,null,"魔枪士（全分支）"),
            new DafCareer(14,14,null,"圣职者（女）（全分支）"),
            new DafCareer(15,15,null,"枪剑士（全分支）"),
            new DafCareer(16,16,null,"弓箭手（全分支）"),
            new DafCareer(17,17,null,"帝国骑士（全分支）"),
            new DafCareer(1001,0,1,"鬼剑士（男） · 剑魂"),
            new DafCareer(1002,0,2,"鬼剑士（男） · 鬼泣"),
            new DafCareer(1003,0,3,"鬼剑士（男） · 狂战士"),
            new DafCareer(1004,0,4,"鬼剑士（男） · 阿修罗"),
            new DafCareer(1005,0,5,"鬼剑士（男） · 剑影"),
            new DafCareer(1017,1,1,"格斗家（女） · 气功师"),
            new DafCareer(1018,1,2,"格斗家（女） · 散打"),
            new DafCareer(1019,1,3,"格斗家（女） · 街霸"),
            new DafCareer(1020,1,4,"格斗家（女） · 柔道家"),
            new DafCareer(1033,2,1,"神枪手（男） · 漫游枪手"),
            new DafCareer(1034,2,2,"神枪手（男） · 枪炮师"),
            new DafCareer(1035,2,3,"神枪手（男） · 机械师"),
            new DafCareer(1036,2,4,"神枪手（男） · 弹药专家"),
            new DafCareer(1037,2,5,"神枪手（男） · 合金战士"),
            new DafCareer(1049,3,1,"魔法师（女） · 元素师"),
            new DafCareer(1050,3,2,"魔法师（女） · 召唤师"),
            new DafCareer(1051,3,3,"魔法师（女） · 战斗法师"),
            new DafCareer(1052,3,4,"魔法师（女） · 魔道学者"),
            new DafCareer(1053,3,5,"魔法师（女） · 小魔女"),
            new DafCareer(1065,4,1,"圣职者（男） · 光明骑士"),
            new DafCareer(1066,4,2,"圣职者（男） · 蓝拳使者"),
            new DafCareer(1067,4,3,"圣职者（男） · 驱魔师"),
            new DafCareer(1068,4,4,"圣职者（男） · 惩戒者"),
            new DafCareer(1081,5,1,"神枪手（女） · 漫游枪手"),
            new DafCareer(1082,5,2,"神枪手（女） · 枪炮师"),
            new DafCareer(1083,5,3,"神枪手（女） · 机械师"),
            new DafCareer(1084,5,4,"神枪手（女） · 弹药专家"),
            new DafCareer(1085,5,5,"神枪手（女） · 协战师"),
            new DafCareer(1097,6,1,"暗夜使者 · 暗星"),
            new DafCareer(1098,6,2,"暗夜使者 · 黑夜术士"),
            new DafCareer(1099,6,3,"暗夜使者 · 忍者"),
            new DafCareer(1100,6,4,"暗夜使者 · 影舞者"),
            new DafCareer(1113,7,1,"格斗家（男） · 气功师"),
            new DafCareer(1114,7,2,"格斗家（男） · 散打"),
            new DafCareer(1115,7,3,"格斗家（男） · 街霸"),
            new DafCareer(1116,7,4,"格斗家（男） · 柔道家"),
            new DafCareer(1129,8,1,"魔法师（男） · 元素爆破师"),
            new DafCareer(1130,8,2,"魔法师（男） · 冰结师"),
            new DafCareer(1131,8,3,"魔法师（男） · 猩红法师"),
            new DafCareer(1132,8,4,"魔法师（男） · 逐风者"),
            new DafCareer(1133,8,5,"魔法师（男） · 次元行者"),
            new DafCareer(1144,9,0,"黑暗武士 · 黑暗武士"),
            new DafCareer(1160,10,0,"缔造者 · 缔造者"),
            new DafCareer(1177,11,1,"鬼剑士（女） · 驭剑士"),
            new DafCareer(1178,11,2,"鬼剑士（女） · 暗殿骑士"),
            new DafCareer(1179,11,3,"鬼剑士（女） · 契魔者"),
            new DafCareer(1180,11,4,"鬼剑士（女） · 流浪武士"),
            new DafCareer(1181,11,5,"鬼剑士（女） · 刃影"),
            new DafCareer(1193,12,1,"守护者 · 精灵骑士"),
            new DafCareer(1194,12,2,"守护者 · 混沌魔灵"),
            new DafCareer(1195,12,3,"守护者 · 帕拉丁"),
            new DafCareer(1196,12,4,"守护者 · 龙骑士"),
            new DafCareer(1209,13,1,"魔枪士 · 征战者"),
            new DafCareer(1210,13,2,"魔枪士 · 决战者"),
            new DafCareer(1211,13,3,"魔枪士 · 狩猎者"),
            new DafCareer(1212,13,4,"魔枪士 · 暗枪士"),
            new DafCareer(1225,14,1,"圣职者（女） · 光明骑士"),
            new DafCareer(1226,14,2,"圣职者（女） · 正义审判者"),
            new DafCareer(1227,14,3,"圣职者（女） · 驱魔师"),
            new DafCareer(1228,14,4,"圣职者（女） · 除恶者"),
            new DafCareer(1229,14,5,"圣职者（女） · 蓝拳使者"),
            new DafCareer(1241,15,1,"枪剑士 · 暗刃"),
            new DafCareer(1242,15,2,"枪剑士 · 特工"),
            new DafCareer(1243,15,3,"枪剑士 · 战线佣兵"),
            new DafCareer(1244,15,4,"枪剑士 · 源能专家"),
            new DafCareer(1257,16,1,"弓箭手 · 缪斯"),
            new DafCareer(1258,16,2,"弓箭手 · 旅人"),
            new DafCareer(1259,16,3,"弓箭手 · 猎人"),
            new DafCareer(1260,16,4,"弓箭手 · 妖护使"),
            new DafCareer(1261,16,5,"弓箭手 · 奇美拉"),
            new DafCareer(1273,17,1,"帝国骑士 · 破浪者")
        };
        internal static int Branch(int job,int growth){return 1000+job*16+growth;}
        internal static DafCareer Find(int id){return Entries.FirstOrDefault(e=>e.Id==id);}
        internal static bool Valid(int id){return Find(id)!=null;}
        internal static int? KnownGrowth(int job,int? growth){return growth.HasValue&&Valid(Branch(job,growth.Value))?growth:null;}
        internal static string Name(int id){var e=Find(id);return e==null?"未知职业":e.Name;}
    }
    public sealed class DafKeyPlan {
        public string Key {get;set;}
        public int Milliseconds {get;set;}
        public List<int> Roles {get;set;}
        public DafKeyPlan(){Key="X";Milliseconds=30;Roles=new List<int>();}
        public override string ToString(){return Key+"    "+Milliseconds+" ms    ·    "+(Roles.Count==0?"全部职业":Roles.Count+" 个职业");}
    }
    public sealed class DafPresetPlan {
        public string Name {get;set;}
        public List<DafKeyPlan> Keys {get;set;}
        public DafPresetPlan(){Name="默认方案";Keys=new List<DafKeyPlan>();}
        public override string ToString(){return Name;}
    }
    public sealed class DafPresetBinding {public int Role {get;set;} public string Preset {get;set;}}
    public sealed class DafSettings {
        public bool Enabled {get;set;}
        public string RuntimePath {get;set;}
        public string DefaultPreset {get;set;}
        public List<DafPresetPlan> Presets {get;set;}
        public List<DafPresetBinding> Bindings {get;set;}
        public DafSettings(){RuntimePath="";DefaultPreset="默认方案";Presets=new List<DafPresetPlan>{new DafPresetPlan()};Bindings=new List<DafPresetBinding>();}
        internal static DafSettings Load(string path){if(!File.Exists(path))return new DafSettings();var s=Files.Read<DafSettings>(path);if(s==null)throw new InvalidDataException("连发配置为空");s.Validate(false);return s;}
        internal void Save(string path){Validate(true);Files.Save(path,this);}
        internal DafSettings Clone(){return new JavaScriptSerializer().Deserialize<DafSettings>(new JavaScriptSerializer().Serialize(this));}
        internal static bool Same(string a,string b){return string.Equals(a,b,StringComparison.OrdinalIgnoreCase);}
        internal static string CleanKey(string key){
            string s=(key??"").Trim();
            // Ordinary native DAF key names only; never accept composite commands or script text.
            if(Regex.IsMatch(s,@"\A(?:[A-Z0-9]|F(?:[1-9]|1[0-2])|Space|Tab|Up|Down|Left|Right|Home|End|PgUp|PgDn|Insert|Delete|Backspace|Numpad[0-9]|LShift|RShift|LControl|RControl|LAlt|RAlt|CapsLock)\z",RegexOptions.IgnoreCase|RegexOptions.CultureInvariant))return s.Length==1?s.ToUpperInvariant():s;
            throw new InvalidOperationException("不支持的普通按键："+s);
        }
        internal static string CleanPreset(string name){string s=(name??"").Trim();if(s.Length<1||s.Length>64||s.IndexOfAny(new[]{'|','[',']','\r','\n','\0','='})>=0||s.IndexOf(".Combo.",StringComparison.OrdinalIgnoreCase)>=0)throw new InvalidOperationException("方案名称无效");return s;}
        internal DafPresetPlan Find(string name){return Presets.FirstOrDefault(p=>Same(p.Name,name));}
        internal void Validate(bool runtime){
            if(Presets==null||Presets.Count<1||Presets.Count>100||Bindings==null)throw new InvalidDataException("连发方案配置无效");
            var names=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
            foreach(var p in Presets){if(p==null||!names.Add(p.Name=CleanPreset(p.Name))||p.Keys==null||p.Keys.Count>128)throw new InvalidDataException("连发方案重复或无效");var keys=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
                foreach(var k in p.Keys){if(k==null||!keys.Add(k.Key=CleanKey(k.Key))||k.Milliseconds<10||k.Milliseconds>999||k.Roles==null||k.Roles.Any(x=>!DafCareers.Valid(x)))throw new InvalidDataException("按键、10–999 ms间隔或职业范围无效");k.Roles=k.Roles.Distinct().OrderBy(x=>x).ToList();}}
            if(!names.Contains(DefaultPreset??""))throw new InvalidDataException("默认方案不存在");
            var assigned=new HashSet<int>();foreach(var b in Bindings)if(b==null||!DafCareers.Valid(b.Role)||!assigned.Add(b.Role)||!names.Contains(b.Preset??""))throw new InvalidDataException("职业方案绑定无效");
            if(runtime&&Enabled)DafRuntimeFiles.RequirePerKeyRuntime(RuntimePath);
        }
        internal DafPresetPlan Resolve(int job,int? growth){
            var actual=DafCareers.KnownGrowth(job,growth);var branch=actual.HasValue?Bindings.FirstOrDefault(b=>b.Role==DafCareers.Branch(job,actual.Value)):null;
            var natural=Bindings.FirstOrDefault(b=>b.Role==job);return Find(branch!=null?branch.Preset:natural!=null?natural.Preset:DefaultPreset);
        }
        internal List<DafKeyPlan> Matched(DafPresetPlan preset,int job,int? growth){
            if(preset==null||job<0||job>17)return new List<DafKeyPlan>();var actual=DafCareers.KnownGrowth(job,growth);
            return preset.Keys.Where(k=>k.Roles.Count==0||k.Roles.Contains(job)||actual.HasValue&&k.Roles.Contains(DafCareers.Branch(job,actual.Value))).ToList();
        }
        internal void RemovePreset(DafPresetPlan p){if(Presets.Count<=1)throw new InvalidOperationException("至少保留一个方案");Presets.Remove(p);Bindings.RemoveAll(x=>Same(x.Preset,p.Name));if(Same(DefaultPreset,p.Name))DefaultPreset=Presets[0].Name;}
        internal void RenamePreset(DafPresetPlan p,string name){name=CleanPreset(name);if(Presets.Any(x=>x!=p&&Same(x.Name,name)))throw new InvalidOperationException("该方案名称已存在");var old=p.Name;p.Name=name;if(Same(DefaultPreset,old))DefaultPreset=name;foreach(var b in Bindings)if(Same(b.Preset,old))b.Preset=name;}
        internal void Bind(int role,string preset){if(!DafCareers.Valid(role)||Find(preset)==null)throw new InvalidOperationException("绑定无效");Bindings.RemoveAll(x=>x.Role==role);Bindings.Add(new DafPresetBinding{Role=role,Preset=preset});}
    }
}
