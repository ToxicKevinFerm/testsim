-- A "WoWSims Sync" button in the character frame's bottom left corner: it reloads the UI, which writes the export.
local ADDON, ns = ...

ns.On("PLAYER_LOGIN", function()
	if not PaperDollFrame then
		return
	end
	local button = CreateFrame("Button", nil, PaperDollFrame, "UIPanelButtonTemplate")
	button:SetSize(104, 20)
	button:SetPoint("BOTTOMLEFT", PaperDollFrame, "BOTTOMLEFT", 10, 10)
	button:SetText("WoWSims Sync")
	button:SetNormalFontObject("GameFontNormalSmall")
	button:SetHighlightFontObject("GameFontHighlightSmall")
	button:SetScript("OnClick", ns.Sync)
	button:SetScript("OnEnter", function(self)
		GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
		GameTooltip:SetText("WoWSims Sync")
		GameTooltip:AddLine("Reloads the UI so WoWSims Desktop sees this character now.", 1, 1, 1, true)
		GameTooltip:Show()
	end)
	button:SetScript("OnLeave", GameTooltip_Hide)
end)
