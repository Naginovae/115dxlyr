using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Web.Script.Serialization;
namespace EpicRoad {
    // Import old saved per-key career restrictions and intervals only after the
    // matching old INI presets have been imported. Never infer missing presets.
    internal static class DafLegacyPlan {
        static IDictionary<string,object> Map(object value){var d=value as IDictionary<string,object>;if(d==null)throw new InvalidDataException("旧职业方案结构不正确");return d;}
        static object Get(IDictionary<string,object> d,string name){object v;return d.TryGetValue(name,out v)?v:null;}
        static int Number(object v){int x;if(!int.TryParse(Convert.ToString(v,CultureInfo.InvariantCulture),NumberStyles.Integer,CultureInfo.InvariantCulture,out x))throw new InvalidDataException("旧职业方案数字无效");return x;}
        static DafKeyPlan Find(DafSettings p,string preset,string key){var plan=p.Find(preset);if(plan==null)throw new InvalidDataException("请先导入对应旧INI方案："+preset);var item=plan.Keys.FirstOrDefault(k=>DafSettings.Same(k.Key,key));if(item==null)throw new InvalidDataException("旧方案按键缺失："+preset+" / "+key);return item;}
        internal static void Import(string path,DafSettings plan){
            var data=Map(new JavaScriptSerializer().DeserializeObject(File.ReadAllText(path)));
            object v=Get(data,"DefaultPreset");if(v!=null&&!string.IsNullOrWhiteSpace(Convert.ToString(v))){if(plan.Find(Convert.ToString(v))==null)throw new InvalidDataException("请先导入旧默认方案");plan.DefaultPreset=Convert.ToString(v);}
            v=Get(data,"CareerPresets");if(v!=null)foreach(var x in Map(v))plan.Bind(Number(x.Key),Convert.ToString(x.Value));
            v=Get(data,"KeyIntervals");if(v!=null)foreach(var preset in Map(v))foreach(var x in Map(preset.Value))Find(plan,preset.Key,x.Key).Milliseconds=Number(x.Value);
            v=Get(data,"KeyRoles");if(v!=null)foreach(var preset in Map(v))foreach(var x in Map(preset.Value)){var list=x.Value as IEnumerable;if(list==null||x.Value is string)throw new InvalidDataException("旧按键职业列表无效");Find(plan,preset.Key,x.Key).Roles=list.Cast<object>().Select(Number).ToList();}
            plan.Validate(false);
        }
    }
}
