using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using Microsoft.Win32;

namespace EpicRoad {
    internal sealed class DafSettingsDialog {
        internal readonly Window View;internal DafSettings Plan {get;private set;}
        readonly Window owner;readonly CheckBox enabled=new CheckBox{Content="启用连发（仅本地游戏前台）"};
        readonly TextBox runtime=new TextBox{IsReadOnly=true};readonly TextBlock status=new TextBlock{TextWrapping=TextWrapping.Wrap,FontSize=12};
        readonly ComboBox presets=new ComboBox{Width=175};readonly TextBox presetName=new TextBox{Width=150};
        readonly ListBox keys=new ListBox{MinWidth=200};readonly TextBox key=new TextBox{Width=84};readonly TextBox interval=new TextBox{Width=80};
        readonly ListBox roles=new ListBox{SelectionMode=SelectionMode.Multiple};readonly ComboBox binding=new ComboBox{Width=228};readonly TextBlock bound=new TextBlock{TextWrapping=TextWrapping.Wrap,FontSize=12};
        DafPresetPlan activePreset;DafKeyPlan activeKey;bool updating;
        internal DafSettingsDialog(Window owner,DafSettings plan,DafRoleContext current){
            this.owner=owner;Plan=plan;View=new Window{Title="连发设置",Width=860,Height=665,MinWidth=800,MinHeight=610,WindowStartupLocation=WindowStartupLocation.CenterOwner,Background=Brush("#F4F6F8"),Foreground=Brush("#182D3A"),FontFamily=owner.FontFamily,FontSize=13};
            if(owner.IsLoaded)View.Owner=owner;
            var surface=new Grid{Background=Brush("#F4F6F8")};View.Content=surface;var root=new DockPanel{Margin=new Thickness(24)};surface.Children.Add(root);
            var footer=new StackPanel{Orientation=Orientation.Horizontal,HorizontalAlignment=HorizontalAlignment.Right,Margin=new Thickness(0,16,0,0)};DockPanel.SetDock(footer,Dock.Bottom);root.Children.Add(footer);
            footer.Children.Add(B("导入旧INI",()=>ImportIni()));footer.Children.Add(B("导入旧职业方案JSON",()=>ImportCareer()));footer.Children.Add(B("保存",()=>Save()));footer.Children.Add(B("取消",()=>View.DialogResult=false));
            var top=new StackPanel();DockPanel.SetDock(top,Dock.Top);root.Children.Add(top);
            top.Children.Add(new TextBlock{Text="DAF 连发方案",FontWeight=FontWeights.SemiBold,FontSize=23,Margin=new Thickness(0,0,0,9)});
            top.Children.Add(new TextBlock{Text=current==null?"等待本地角色选择。未确认的职业不会启用连发。":"当前已确认："+current.ToString(),Margin=new Thickness(0,0,0,9),Foreground=Brush("#436661")});
            enabled.IsChecked=Plan.Enabled;top.Children.Add(enabled);
            var rt=new DockPanel{Margin=new Thickness(0,9,0,3)};var browse=B("选择运行文件",()=>Browse());DockPanel.SetDock(browse,Dock.Right);rt.Children.Add(browse);runtime.Text=Plan.RuntimePath??"";runtime.VerticalContentAlignment=VerticalAlignment.Center;rt.Children.Add(runtime);top.Children.Add(rt);top.Children.Add(status);RefreshStatus();
            top.Children.Add(new TextBlock{Text="仅使用原有本地已核验运行体，不下载、修改或替代DAF；旧版原始文件和INI不变。",FontSize=12,Foreground=Brush("#496477"),TextWrapping=TextWrapping.Wrap,Margin=new Thickness(0,4,0,12)});
            var presetsRow=new StackPanel{Orientation=Orientation.Horizontal};presetsRow.Children.Add(new TextBlock{Text="连发方案",VerticalAlignment=VerticalAlignment.Center,Margin=new Thickness(0,0,7,0)});presetsRow.Children.Add(presets);presetName.Margin=new Thickness(8,0,0,0);presetsRow.Children.Add(presetName);presetsRow.Children.Add(B("新增",()=>AddPreset()));presetsRow.Children.Add(B("重命名",()=>Rename()));presetsRow.Children.Add(B("默认",()=>SetDefault()));presetsRow.Children.Add(B("删除",()=>RemovePreset()));top.Children.Add(presetsRow);
            var bindRow=new StackPanel{Orientation=Orientation.Horizontal,Margin=new Thickness(0,8,0,12)};bindRow.Children.Add(binding);bindRow.Children.Add(B("绑定本方案",()=>Bind()));bindRow.Children.Add(B("取消绑定",()=>Unbind()));bound.VerticalAlignment=VerticalAlignment.Center;bound.Margin=new Thickness(8,0,0,0);bindRow.Children.Add(bound);top.Children.Add(bindRow);
            var grid=new Grid();grid.ColumnDefinitions.Add(new ColumnDefinition{Width=new GridLength(230)});grid.ColumnDefinitions.Add(new ColumnDefinition{Width=new GridLength(14)});grid.ColumnDefinitions.Add(new ColumnDefinition{Width=new GridLength(1,GridUnitType.Star)});root.Children.Add(grid);
            var left=new DockPanel();grid.Children.Add(left);var keyButtons=new StackPanel{Orientation=Orientation.Horizontal};DockPanel.SetDock(keyButtons,Dock.Bottom);keyButtons.Children.Add(B("新增按键",()=>AddKey()));keyButtons.Children.Add(B("删除按键",()=>DeleteKey()));left.Children.Add(keyButtons);left.Children.Add(keys);
            var right=new DockPanel();Grid.SetColumn(right,2);grid.Children.Add(right);var fields=new StackPanel{Orientation=Orientation.Horizontal,Margin=new Thickness(0,0,0,10)};DockPanel.SetDock(fields,Dock.Top);fields.Children.Add(new TextBlock{Text="按键",VerticalAlignment=VerticalAlignment.Center,Margin=new Thickness(0,0,6,0)});fields.Children.Add(key);fields.Children.Add(new TextBlock{Text="间隔 ms",Margin=new Thickness(16,0,6,0),VerticalAlignment=VerticalAlignment.Center});fields.Children.Add(interval);fields.Children.Add(B("应用本键",()=>ApplyKey()));right.Children.Add(fields);
            var roleHead=new StackPanel{Orientation=Orientation.Horizontal,Margin=new Thickness(0,0,0,6)};DockPanel.SetDock(roleHead,Dock.Top);roleHead.Children.Add(new TextBlock{Text="按键适用职业（可多选；不选则全部）",VerticalAlignment=VerticalAlignment.Center});roleHead.Children.Add(B("全部职业",()=>roles.UnselectAll()));right.Children.Add(roleHead);right.Children.Add(roles);
            roles.ItemsSource=DafCareers.Entries;binding.ItemsSource=DafCareers.Entries;binding.SelectionChanged+=(s,e)=>RefreshBinding();
            presets.SelectionChanged+=(s,e)=>{if(updating)return;var next=presets.SelectedItem as DafPresetPlan;try{ApplyKey();UsePreset(next);}catch(Exception ex){Error(ex);updating=true;presets.SelectedItem=activePreset;updating=false;}};
            keys.SelectionChanged+=(s,e)=>{if(updating)return;var next=keys.SelectedItem as DafKeyPlan;try{ApplyKey();UseKey(next);}catch(Exception ex){Error(ex);updating=true;keys.SelectedItem=activeKey;updating=false;}};
            RefreshPresets(Plan.Find(Plan.DefaultPreset)??Plan.Presets[0]);
        }
        static Brush Brush(string s){return (Brush)new BrushConverter().ConvertFromString(s);}
        Button B(string text,Action action){var b=new Button{Content=text,Margin=new Thickness(6,0,0,0),Padding=new Thickness(8,5,8,5),Cursor=System.Windows.Input.Cursors.Hand};var style=owner.TryFindResource("Small") as Style;if(style!=null)b.Style=style;b.Click+=(s,e)=>{try{action();}catch(Exception ex){Error(ex);}};return b;}
        void Error(Exception e){MessageBox.Show(View,e.Message,"连发设置",MessageBoxButton.OK,MessageBoxImage.Warning);}
        void RefreshStatus(){status.Text=DafRuntimeFiles.Describe(runtime.Text);status.Foreground=Brush("#496477");}
        void Browse(){var d=new OpenFileDialog{Title="选择旧自修版已授权的本地DAF运行程序",Filter="DAF运行程序|*.exe",CheckFileExists=true};if(d.ShowDialog(View)==true){runtime.Text=d.FileName;RefreshStatus();}}
        void RefreshPresets(DafPresetPlan p){updating=true;presets.ItemsSource=null;presets.ItemsSource=Plan.Presets;presets.SelectedItem=p;updating=false;UsePreset(p);}
        void UsePreset(DafPresetPlan p){activePreset=p;activeKey=null;updating=true;presetName.Text=p==null?"":p.Name;keys.ItemsSource=null;keys.ItemsSource=p==null?null:p.Keys;keys.SelectedIndex=p!=null&&p.Keys.Count>0?0:-1;updating=false;UseKey(keys.SelectedItem as DafKeyPlan);RefreshBinding();}
        void UseKey(DafKeyPlan k){activeKey=k;updating=true;key.Text=k==null?"":k.Key;interval.Text=k==null?"":k.Milliseconds.ToString(CultureInfo.InvariantCulture);roles.UnselectAll();if(k!=null)foreach(var r in DafCareers.Entries)if(k.Roles.Contains(r.Id))roles.SelectedItems.Add(r);key.IsEnabled=interval.IsEnabled=roles.IsEnabled=k!=null;updating=false;}
        void ApplyKey(){if(activeKey==null)return;string k=DafSettings.CleanKey(key.Text);int ms;if(!int.TryParse(interval.Text,NumberStyles.Integer,CultureInfo.InvariantCulture,out ms)||ms<10||ms>999)throw new InvalidOperationException("每键间隔应为10–999ms");if(activePreset.Keys.Any(x=>x!=activeKey&&DafSettings.Same(x.Key,k)))throw new InvalidOperationException("按键重复");activeKey.Key=k;activeKey.Milliseconds=ms;activeKey.Roles=roles.SelectedItems.Cast<DafCareer>().Select(x=>x.Id).Distinct().ToList();updating=true;keys.Items.Refresh();updating=false;}
        void AddPreset(){ApplyKey();string n=DafSettings.CleanPreset(presetName.Text);if(Plan.Find(n)!=null)throw new InvalidOperationException("请填写新的方案名称");var p=new DafPresetPlan{Name=n};Plan.Presets.Add(p);RefreshPresets(p);}
        void Rename(){ApplyKey();Plan.RenamePreset(activePreset,presetName.Text);RefreshPresets(activePreset);}
        void SetDefault(){ApplyKey();Plan.DefaultPreset=activePreset.Name;RefreshBinding();}
        void RemovePreset(){if(MessageBox.Show(View,"删除所选方案及其职业绑定？","连发设置",MessageBoxButton.YesNo,MessageBoxImage.Question)!=MessageBoxResult.Yes)return;Plan.RemovePreset(activePreset);RefreshPresets(Plan.Find(Plan.DefaultPreset));}
        void AddKey(){ApplyKey();if(activePreset==null)return;string next="XASDFGHQWERTYZCVBNM1234567890".Select(c=>c.ToString()).FirstOrDefault(x=>!activePreset.Keys.Any(existing=>DafSettings.Same(existing.Key,x)));if(next==null)throw new InvalidOperationException("请先调整已有按键");var k=new DafKeyPlan{Key=next};activePreset.Keys.Add(k);updating=true;keys.Items.Refresh();keys.SelectedItem=k;updating=false;UseKey(k);}
        void DeleteKey(){if(activeKey==null)return;activePreset.Keys.Remove(activeKey);updating=true;keys.Items.Refresh();keys.SelectedIndex=activePreset.Keys.Count>0?0:-1;updating=false;UseKey(keys.SelectedItem as DafKeyPlan);}
        void RefreshBinding(){var r=binding.SelectedItem as DafCareer;var b=r==null?null:Plan.Bindings.FirstOrDefault(x=>x.Role==r.Id);bound.Text="默认："+Plan.DefaultPreset+(r==null?"":b==null?" · 未绑定":" · 当前绑定："+b.Preset);}
        void Bind(){ApplyKey();var r=binding.SelectedItem as DafCareer;if(r==null)throw new InvalidOperationException("请选择职业");Plan.Bind(r.Id,activePreset.Name);RefreshBinding();}
        void Unbind(){var r=binding.SelectedItem as DafCareer;if(r!=null)Plan.Bindings.RemoveAll(b=>b.Role==r.Id);RefreshBinding();}
        void ImportIni(){ApplyKey();var d=new OpenFileDialog{Title="选择旧DAF config.ini",Filter="INI配置|*.ini",CheckFileExists=true};if(d.ShowDialog(View)!=true)return;var imported=DafRuntimeFiles.ImportIni(d.FileName);if(imported.Any(p=>Plan.Find(p.Name)!=null)&&MessageBox.Show(View,"同名方案将替换按键/间隔；只导入连发配置，不导入辅助动作。","连发设置",MessageBoxButton.YesNo)!=MessageBoxResult.Yes)return;var merged=Plan.Clone();foreach(var p in imported){var old=merged.Find(p.Name);if(old!=null)merged.Presets.Remove(old);merged.Presets.Add(p);}merged.Validate(false);Plan=merged;RefreshPresets(Plan.Find(imported[0].Name));}
        void ImportCareer(){ApplyKey();var d=new OpenFileDialog{Title="选择旧DAF职业方案 JSON",Filter="JSON方案|*.json",CheckFileExists=true};if(d.ShowDialog(View)!=true)return;var imported=Plan.Clone();DafLegacyPlan.Import(d.FileName,imported);Plan=imported;RefreshPresets(Plan.Find(Plan.DefaultPreset));}
        void Save(){ApplyKey();Plan.Enabled=enabled.IsChecked==true;Plan.RuntimePath=runtime.Text;Plan.Validate(true);View.DialogResult=true;}
    }
}
