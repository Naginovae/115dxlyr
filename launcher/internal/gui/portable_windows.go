package gui

const emptyClient = "未选择。请选择 DNF.exe 所在的文件夹。"

func (u *UI) SetClientDirectory(dir string) {
	if dir == "" {
		dir = emptyClient
	}
	setWindowText(u.hClientDir, dir)
	procInvalidateRect.Call(u.hClientDir, 0, 1)
}

// Use the existing two-panel window, but keep the server lifecycle in the
// server console. The player can only select a local client and connect.
func (u *UI) createPortableControls(s Initial) {
	const (
		label        = wsChild | wsVisible | ssNoPrefix
		button       = wsChild | wsVisible | wsTabStop | bsPushButton
		radio        = wsChild | wsVisible | wsTabStop | bsAutoRadioButton
		pathEllipsis = 0x8000
	)
	u.addControl("STATIC", "史诗之路", label, 0, 36, 36, 420, 42, idTitleLeft, u.fontTitle)
	u.hSrvStat = u.addControl("STATIC", Decorate(s.ServerStatus, s.ServerLevel), label, 0, 36, 116, 308, 28, idServerStatus, u.fontStatus)
	u.hRefresh = u.addControl("BUTTON", "重新检测", button, 0, 384, 111, 134, 36, idRefresh, u.fontButton)
	u.addControl("STATIC", "127.0.0.1     /     39400    ·    39401    ·    40629", label, 0, 36, 154, 460, 24, idServerInfo, u.fontSmall)
	u.addControl("STATIC", "游戏客户端", label, 0, 36, 217, 282, 28, idClientLabel, u.fontSection)
	u.hChoose = u.addControl("BUTTON", "选择客户端目录…", button, 0, 354, 211, 164, 40, idChooseClient, u.fontButton)
	u.hClientDir = u.addControl("STATIC", "", label|pathEllipsis, 0, 36, 271, 482, 30, idClientDir, u.fontLabel)
	u.SetClientDirectory(s.ClientDir)
	u.addControl("STATIC", "画面渲染", label, 0, 54, 368, 355, 24, idRenderTitle, u.fontLabel)
	u.hRender11 = u.addControl("BUTTON", "DirectX 11  (推荐)", radio|wsGroup, 0, 54, 399, 216, 23, idRenderD3D11, u.fontLabel)
	u.hRender9 = u.addControl("BUTTON", "DirectX 9", radio, 0, 286, 399, 198, 23, idRenderD3D9, u.fontLabel)
	u.addControl("STATIC", "遇到画面兼容问题时，可以切换渲染方式后重新启动。", label, 0, 54, 435, 444, 22, idRenderHint, u.fontSmall)
	u.addControl("STATIC", "115  /  本地模式", label, 0, 36, 535, 224, 26, idFooter, u.fontSmall)
	u.hDiag = u.addControl("BUTTON", "启动诊断", button, 0, 245, 524, 126, 36, idBtnDiagnostics, u.fontButton)
	u.hOpenLog = u.addControl("BUTTON", "查看日志", button, 0, 384, 524, 134, 36, idBtnOpenLog, u.fontButton)
	u.addControl("STATIC", "进入游戏", label, 0, 588, 43, 324, 36, idLoginTitle, u.fontSection)
	u.addControl("STATIC", "本地账号", label, 0, 588, 113, 320, 24, idAccountLabel, u.fontLabel)
	u.hAccount = u.addControl("EDIT", s.Account, wsChild|wsVisible|wsBorder|wsTabStop|esAutoHScroll, 0, 588, 142, 332, 36, idAccountEdit, u.fontLabel)
	u.hRemember = u.addControl("BUTTON", "在本机记住账号", wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 0, 588, 197, 300, 26, idRemember, u.fontLabel)
	u.addControl("STATIC", "首次使用可自定账号。已有角色请沿用原账号，\r\n并确认本机启动的是原来的服务端。", label, 0, 588, 240, 332, 51, idPassLabel, u.fontSmall)
	u.hEnter = u.addControl("BUTTON", "进入游戏", wsChild|wsVisible|wsTabStop|bsDefPushButton, 0, 588, 317, 332, 54, idBtnEnter, u.fontBigBtn)
	u.hFlowStat = u.addControl("STATIC", Decorate(s.FlowStatus, s.FlowLevel), label, 0, 588, 393, 332, 86, idFlowStatus, u.fontLabel)
	u.addControl("STATIC", "连接前请先运行「1-启动服务端.cmd」，\r\n看到 ready 后保持服务端窗口开启。", label, 0, 588, 519, 332, 54, idLogLabel, u.fontSmall)
	if s.Remember {
		procSendMessageW.Call(u.hRemember, bmSetCheck, bstChecked, 0)
	}
	render := u.hRender11
	if s.RenderMode == "d3d9" {
		render = u.hRender9
	}
	procSendMessageW.Call(render, bmSetCheck, bstChecked, 0)
	u.SetButtonsNow(false, false, s.EnterEnabled)
}
