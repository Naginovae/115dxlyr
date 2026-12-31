# 史诗之路 · 56.7.15

Windows 本地服务端、GM 工具和登录器源码。本次快照对应 v8，基于 [DNF115CN Go 开源项目](https://gitee.com/taigaikaiyuan115/dnf115cn-go) 的 `f1c0949` 版本继续开发，保留原项目的 [AGPL-3.0 许可证](LICENSE)。

**仓库只提供源码。** 编译后仍需自行准备匹配的 56.7.15 运行数据和客户端。仓库不包含游戏本体、PVF、可执行文件、账号、角色存档或运行日志。

## v8 更新

- 对照 [12 月 24 日职业更新](https://dnf.qq.com/cp/a20261224job/) 和 56.7.15 客户端，补齐 15 条技能定义，更新转职赠送、觉醒、学习条件、进化与突破校验。战斗法师 100 级及以上完成三觉后自动获得「普希娅之护」。
- 补齐召唤师预设中的「瞬影无踪」。使用临时存档回放了 71 份满级方案，分别验证有、无技能等级契约时的分配。客户端按钮能否显示预览仍需游戏内确认。
- 技能指令锁按角色保存，锁定和解锁后立即刷新，换角色后恢复对应状态。旧版未保存的锁需要重新设置一次。
- 进城后同步已入库的时装，修复 GM 直发时装在重选角色后可能不显示的问题。
- 接入风振的五个修炼道场入口，训练不消耗疲劳和技能材料，也不产生普通地下城收益。
- 单独运行新版 GM 时可选择服务端根目录，详见[使用说明](docs/启动器与GM使用说明.md)。

### 召唤师没有预览时

115 级三觉召唤师可在普通城镇的普通聊天中单独发送 `召唤师自动加点`。这会**直接应用第一页方案**，包括技能、进化和突破，没有二次确认。两页共用 SP。任一页已经花费 SP，或第一页已有进化、突破时，服务端会保留原方案。

## v7 更新

- 晴烟地区的六张普通地下城支持五档难度，继续校验等级、剧情进度、名望和疲劳。
- 修复战斗法师「节奏炫纹」的学习与保存。
- 命运抉择Ⅲ支持每日和累计任务、奖励领取以及关底遗迹与养成点数同步。
- 包含奥德赛、快捷键保存、技能加点和连接稳定性相关改动，以及新版 GM 网页界面。

## 编译

使用 64 位 Windows、Go 1.26.5 及带有 WPF 和 C# 编译器的 .NET Framework 4.8。将 Go 加入 PATH，首次编译时需要下载或提前缓存 `server/go.mod` 和 `server/go.sum` 指定的依赖。

在仓库根目录双击 `0-编译全部.cmd`，或在 PowerShell 中执行以下命令。只编译登录器与桌面启动器时，使用 `1-编译登录器.cmd`。

```powershell
& '.\0-编译全部.cmd' --check
```

| 程序 | 源码入口 | 编译产物 |
|---|---|---|
| 服务端 | `server/cmd/channelprobe` | `server/bin/channelprobe-v5-cn567.exe` |
| GM 工具 | `server/cmd/adminserver` 和 `server/internal/adminweb` | `史诗之路GM.exe` |
| 命令行登录器 | `launcher/cmd/launcher` | `launcher/bin/dnf-launcher-v0-console.exe` |
| 窗口登录器 | `launcher/cmd/launcher` | `launcher/bin/dnf-launcher-v0.exe` |
| 桌面启动器 | `launcher/desktop` | `史诗之路启动器.exe` |

## 接入已有本地环境

更新前退出客户端和 GM、停止服务端，备份原程序和存档。按上表的相对路径放置编译产物，保留已有的运行配置、配套组件、`server/catalogs/cn-permanent`、`server/fixtures` 和 `launcher/fixtures`。启动方式和 GM 用法见[操作说明](docs/启动器与GM使用说明.md)。

神之试炼和罗米奥的原生任务页共用活动编号 2666。仅在客户端已适配试炼任务页时，将 `server/configs/destiny3-missions-567.txt` 一并复制到运行环境。使用罗米奥原生面板的环境请保留原来的开关状态。

## 验证

服务端和登录器分别是独立的 Go 模块。以下命令只检查所有包与测试能否编译，不会启动游戏。部分回放测试需要额外的本地目录、脚本缓存或二进制样本，这些文件未随源码发布。

```powershell
Push-Location server
go mod verify
go test -run '^$' ./...
Pop-Location
Push-Location launcher
go test -run '^$' ./...
Pop-Location
```
