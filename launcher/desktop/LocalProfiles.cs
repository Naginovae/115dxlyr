using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Text.RegularExpressions;
using System.Security.Cryptography;
using System.Web.Script.Serialization;

namespace EpicRoad {
    internal static class Files {
        internal static T Read<T>(string path) {
            return new JavaScriptSerializer().Deserialize<T>(File.ReadAllText(path, Encoding.UTF8));
        }
        internal static void Save(string file, object data, bool createOnly = false) {
            Directory.CreateDirectory(Path.GetDirectoryName(file));
            string temp = file + "." + Guid.NewGuid().ToString("N") + ".tmp";
            try {
                File.WriteAllText(temp, new JavaScriptSerializer().Serialize(data), new UTF8Encoding(false));
                if (!createOnly && File.Exists(file)) File.Replace(temp, file, null);
                else File.Move(temp, file);
            } finally { if (File.Exists(temp)) File.Delete(temp); }
        }
        internal static bool Same(string a, string b) {
            return !string.IsNullOrEmpty(a) && !string.IsNullOrEmpty(b) &&
                string.Equals(Path.GetFullPath(a), Path.GetFullPath(b), StringComparison.OrdinalIgnoreCase);
        }
    }
    internal sealed class LocalProfile {
        public string id {get;set;}
        public string name {get;set;}
        public string salt {get;set;}
        public string verifier {get;set;}
        public int rounds {get;set;}
    }
    internal sealed class LocalProfiles {
        internal const string Original = "local_test01";
        internal readonly string Home;
        readonly string accounts;
        internal LocalProfiles(string home) {
            Home = home;
            accounts = Path.Combine(home, "accounts");
        }
        internal static string Canonical(string value) {
            string name = (value ?? "").Trim().ToLowerInvariant();
            if (!Regex.IsMatch(name, @"\A[a-z0-9_\u4e00-\u9fff]{1,24}\z"))
                throw new InvalidOperationException("账号可用 1 至 24 个汉字、英文字母、数字或下划线。");
            return name;
        }
        string Record(string name) { return Path.Combine(accounts, "user-" + Canonical(name) + ".json"); }
        internal bool Exists(string name) { return File.Exists(Record(name)); }
        internal string Database(string id) {
            if (id == "default") return Path.Combine(Home, "characters.sqlite");
            if (id == null || !Regex.IsMatch(id, @"\A[0-9a-f]{32}\z")) throw new InvalidDataException("账号存档编号无效。");
            return Path.Combine(Home, "profiles", id, "characters.sqlite");
        }
        static byte[] Derive(string password, byte[] salt, int rounds) {
            using (var h = new Rfc2898DeriveBytes(password, salt, rounds, HashAlgorithmName.SHA256)) return h.GetBytes(32);
        }
        internal LocalProfile Register(string name, string password, string confirm) {
            name = Canonical(name);
            if (password != confirm) throw new InvalidOperationException("两次输入的密码不一致。");
            if (string.IsNullOrWhiteSpace(password) || password.Length < 6 || password.Length > 128)
                throw new InvalidOperationException("密码长度应为 6 至 128 位，请使用专门的本地密码。");
            if (Exists(name)) throw new InvalidOperationException("该本地账号已注册，请切换到登录。");
            byte[] salt = new byte[16];
            using (var rng = RandomNumberGenerator.Create()) rng.GetBytes(salt);
            var p = new LocalProfile { name=name, id=name==Original ? "default" : Guid.NewGuid().ToString("N"),
                salt=Convert.ToBase64String(salt), rounds=600000 };
            p.verifier = Convert.ToBase64String(Derive(password,salt,p.rounds));
            Files.Save(Record(name), p, true);
            return p;
        }
        internal LocalProfile Login(string name, string password) {
            name = Canonical(name);
            if (!Exists(name)) throw new InvalidOperationException("账号未注册，请先在本机注册。");
            LocalProfile p = Files.Read<LocalProfile>(Record(name));
            if (p == null || p.name != name || (p.id=="default") != (name==Original) || p.rounds!=600000)
                throw new InvalidDataException("账号记录异常，请检查本地备份。");
            Database(p.id);
            byte[] hash = Convert.FromBase64String(p.verifier);
            byte[] actual = Derive(password,Convert.FromBase64String(p.salt),p.rounds);
            int diff = actual.Length ^ hash.Length;
            for (int i=0; i<Math.Min(hash.Length,actual.Length); i++) diff |= actual[i]^hash[i];
            if (diff != 0) throw new InvalidOperationException("密码不正确，请重新输入。");
            return p;
        }
        internal void Select(LocalProfile p) {
            string db = Database(p.id);
            Directory.CreateDirectory(Path.GetDirectoryName(db));
            Files.Save(Path.Combine(Home,"selected-profile.json"),new { id=p.id, name=p.name });
        }
    }
}
