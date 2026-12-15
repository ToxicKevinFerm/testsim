-- Offline harness for WoWSimsLink: a stubbed WoW API, the addon's files loaded in .toc order, events fired by hand.
-- Run: NODE_PATH=<dir with fengari> node run.js
local ADDON_DIR = TEST_DIR .. "/../WoWSimsLink/"
local failures = 0
local check

-- Chat output -----------------------------------------------------------------------------------------------------
local chat = {}
local realPrint = print
print = function(...)
	local parts = {}
	for i = 1, select("#", ...) do
		parts[i] = tostring((select(i, ...)))
	end
	table.insert(chat, table.concat(parts, " "))
end
local function say(s)
	realPrint(s)
end
check = function(cond, what)
	if cond then
		say("ok   " .. what)
	else
		failures = failures + 1
		say("FAIL " .. what)
	end
end
local function chatHas(pattern)
	for _, line in ipairs(chat) do
		if line:find(pattern) then
			return true
		end
	end
	return false
end

-- Frames, events, timers --------------------------------------------------------------------------------------------
local eventFrames = {}
local function newFrame()
	local f = { events = {}, scripts = {} }
	function f:RegisterEvent(e)
		self.events[e] = true
	end
	function f:SetScript(k, fn)
		self.scripts[k] = fn
		if k == "OnEvent" then
			table.insert(eventFrames, self)
		end
	end
	function f:HookScript(k, fn)
		self.scripts[k] = fn
	end
	local noop = function() end
	f.SetSize, f.SetPoint, f.SetText, f.SetNormalFontObject, f.SetHighlightFontObject = noop, noop, noop, noop, noop
	return f
end
local createdButtons = {}
function CreateFrame(kind, name, parent, template)
	local f = newFrame()
	if kind == "Button" then
		table.insert(createdButtons, { parent = parent, template = template, frame = f })
	end
	return f
end
local function fire(event, ...)
	for _, f in ipairs(eventFrames) do
		if f.events[event] then
			f.scripts.OnEvent(f, event, ...)
		end
	end
end
local timers = {}
C_Timer = {
	After = function(_, fn)
		table.insert(timers, fn)
	end,
}
local function flush()
	for _ = 1, 50 do
		if #timers == 0 then
			return
		end
		local run = timers
		timers = {}
		for _, fn in ipairs(run) do
			fn()
		end
	end
end

-- Game state ------------------------------------------------------------------------------------------------------
local now = 1765833245
local inCombat = false
local cached = {}
local function link(id, rest)
	return "|cnIQ4:|Hitem:" .. id .. (rest or ":::::::") .. "|h[Item " .. id .. "]|h|r"
end
local equipped = {
	[1] = { id = 16677, rest = ":2543:0:0:0:0:0" },
	[11] = { id = 1001 },
	[12] = { id = 1002 },
	[18] = { id = 18323 },
}
local bags = { [0] = { [1] = { id = 19107, count = 1 }, [3] = { id = 22321, count = 1 }, [4] = { id = 1003, count = 1 } }, [2] = { [1] = { id = 4306, count = 20 } } }
local bank = { [6] = { [1] = { id = 7000, count = 2 } } }
for _, v in pairs(equipped) do
	cached[v.id] = true
end
for _, b in pairs(bags) do
	for _, v in pairs(b) do
		cached[v.id] = true
	end
end
cached[7000] = true
cached[16677] = false -- the head piece's link comes back nil until it loads

function GetRealmName()
	return "Isold"
end
function UnitName(unit)
	if unit == "player" then
		return "Neteyes"
	end
	if unit == "pet" then
		return "Snap"
	end
end
function UnitClass()
	return "Hunter", "HUNTER", 3
end
function UnitRace()
	return "Orc", "Orc", 2
end
function UnitFactionGroup()
	return "Horde", "Horde"
end
function UnitLevel()
	return 60
end
function GetGuildInfo()
	return "Ashen Vigil", "Member", 3
end
function GetServerTime()
	return now
end
function UnitExists(unit)
	return unit == "pet"
end
function UnitCreatureFamily()
	return "Raptor", 11
end
function GetProfessions()
	return 1, nil, nil, nil, 2
end
function GetProfessionInfo(i)
	if i == 1 then
		return "Engineering", 0, 300, 300, 0, 0, 202
	end
	return "Cooking", 0, 150, 300, 0, 0, 185
end
function GetInventoryItemID(_, slot)
	return equipped[slot] and equipped[slot].id
end
function GetInventoryItemLink(_, slot)
	local e = equipped[slot]
	if e and cached[e.id] then
		return link(e.id, e.rest)
	end
end
NUM_BAG_SLOTS = 4
local requested = {}
C_Item = {
	RequestLoadItemDataByID = function(id)
		requested[id] = true
	end,
	GetItemCount = function(id)
		for _, b in pairs(bags) do
			for _, v in pairs(b) do
				if v.id == id then
					return v.count
				end
			end
		end
		return 0
	end,
}
local equipCalls = {}
C_Item.EquipItemByName = function(id, slot)
	table.insert(equipCalls, { id = id, slot = slot })
	equipped[slot] = { id = id }
end
C_Item.GetItemIconByID = function(id)
	return 1000000 + id
end
local savedSets = {}
C_EquipmentSet = {
	CanUseEquipmentSets = function()
		return true
	end,
	ClearIgnoredSlotsForSave = function() end,
	IgnoreSlotForSave = function() end,
	GetEquipmentSetID = function(name)
		for i, set in ipairs(savedSets) do
			if set.name == name then
				return i
			end
		end
	end,
	CreateEquipmentSet = function(name, icon)
		table.insert(savedSets, { name = name, icon = icon, items = {} })
	end,
	SaveEquipmentSet = function(id, icon)
		savedSets[id].icon = icon
		savedSets[id].resaved = true
	end,
}
StaticPopupDialogs = {}
local popups = {}
function StaticPopup_Show(name, text)
	table.insert(popups, { name = name, text = text })
end
C_Container = {
	GetContainerNumSlots = function(bag)
		if bags[bag] or bank[bag] then
			return 16
		end
		return 0
	end,
	GetContainerItemInfo = function(bag, slot)
		local v = (bags[bag] or bank[bag] or {})[slot]
		if not v then
			return nil
		end
		return { itemID = v.id, stackCount = v.count, hyperlink = cached[v.id] and link(v.id) or nil }
	end,
	GetContainerItemLink = function()
		return nil
	end,
}
Enum = {
	BankType = { Character = 0, Account = 2 },
	BagIndex = { CharacterBankTab_1 = 6 },
	PlayerInteractionType = { Banker = 8 },
	TooltipDataType = { Item = 0 },
}
C_Bank = {
	FetchPurchasedBankTabIDs = function(kind)
		return kind == 0 and { 6 } or {}
	end,
}
function InCombatLockdown()
	return inCombat
end
local reloads = 0
function ReloadUI()
	reloads = reloads + 1
end
SlashCmdList = {}
function strtrim(s)
	return (s:gsub("^%s+", ""):gsub("%s+$", ""))
end
date = os.date
PaperDollFrame = newFrame()
GameTooltip = newFrame()
function GameTooltip_Hide() end
local tooltipCall
TooltipDataProcessor = {
	AddTooltipPostCall = function(kind, fn)
		if kind == Enum.TooltipDataType.Item then
			tooltipCall = fn
		end
	end,
}

-- Talents: group 1 has config 101, group 2 config 102. Node 3 has no ranks; 102 is not loaded on the first reads.
local configLoaded = { [101] = true, [102] = false }
local nodes = {
	[101] = { [1] = { def = 134422, rank = 5 }, [2] = { def = 134438, rank = 3 }, [3] = { def = 134437, rank = 0 } },
	[102] = { [1] = { def = 134478, rank = 2 } },
}
C_SpecializationInfo = {
	GetActiveSpecGroup = function()
		return 1
	end,
	GetCombatConfigIDForSpecGroup = function(g)
		return ({ 101, 102 })[g]
	end,
}
function GetNumSpecGroups()
	return 2
end
C_Traits = {
	GetConfigInfo = function(id)
		if configLoaded[id] then
			return { treeIDs = { id * 10 } }
		end
	end,
	GetTreeNodes = function(tree)
		local out = {}
		for nodeID in pairs(nodes[tree / 10]) do
			table.insert(out, nodeID)
		end
		return out
	end,
	GetNodeInfo = function(configID, nodeID)
		local n = nodes[configID][nodeID]
		return { currentRank = n.rank, activeEntry = { entryID = nodeID } }
	end,
	GetEntryInfo = function(configID, entryID)
		return { definitionID = nodes[configID][entryID].def }
	end,
}

-- Load the addon -------------------------------------------------------------------------------------------------
local ns = {}
local function loadAddon()
	for _, file in ipairs({ "Inbox.lua", "Core.lua", "Export.lua", "Results.lua", "UI.lua" }) do
		local chunk = assert(loadfile(ADDON_DIR .. file))
		chunk("WoWSimsLink", ns)
	end
end
loadAddon()
check(WoWSimsLinkInbox == nil, "Inbox.lua as shipped holds nil")

-- The app's inbox, as Inbox.lua would hold it after a write.
WoWSimsLinkInbox = {
	format = 1,
	id = "20261215T211405",
	app = { version = "0.4.1", latest = "0.4.2" },
	characters = {
		["Isold/Neteyes"] = {
			dps = 1068.2,
			spec = "Survival · Weave",
			fight = "Thunderhoof",
			upgrades = { [280020] = { dps = 31.2, source = "Thunderhoof" } },
			sets = { { name = "WoWSims · Thunderhoof", items = { [18] = 19107, [14] = 22321, [11] = 1002, [12] = 1001, [5] = 9999 } } },
		},
	},
}

fire("PLAYER_LOGIN")
check(type(WoWSimsLinkDB) == "table" and WoWSimsLinkDB.format == 1, "DB created with format 1")
check(#createdButtons == 1 and createdButtons[1].parent == PaperDollFrame, "sync button on PaperDollFrame")
fire("PLAYER_ENTERING_WORLD", true, false)
check(chatHas("WoWSims Desktop 0.4.2 is out") and chatHas("you run 0.4.1"), "a newer app is mentioned in game")
check(#popups == 1 and popups[1].name == "WOWSIMSLINK_SET" and popups[1].text == "Thunderhoof", "gear set popup shown")
check(type(StaticPopupDialogs.WOWSIMSLINK_SET.OnAccept) == "function", "the popup's Create set button is wired")

-- First rebuild: the head piece's link and config 102 are not loaded, so no entry is written yet.
timers[1]()
table.remove(timers, 1)
local key = "Isold/Neteyes"
local e = WoWSimsLinkDB.characters[key]
check(e == nil or e.updated == nil, "no first entry while a link or talents are missing")
check(requested[16677], "the missing item is requested")
check(#timers == 1, "a retry is scheduled")

cached[16677] = true
configLoaded[102] = true
flush()
e = WoWSimsLinkDB.characters[key]
check(e and e.updated == now, "entry written once everything loaded")
check(e.name == "Neteyes" and e.realm == "Isold" and e.class == "HUNTER" and e.race == "Orc", "identity")
check(e.faction == "Horde" and e.level == 60 and e.guild == "Ashen Vigil" and e.activeGroup == 1, "faction, level, guild, group")
check(e.groups[1].talents[134422] == 5 and e.groups[1].talents[134438] == 3, "group 1 ranks")
check(e.groups[1].talents[134437] == nil, "rank 0 left out")
check(e.groups[2].talents[134478] == 2, "group 2 ranks")
check(e.equipped[1] == "item:16677:2543:0:0:0:0:0", "head item string, no color code: " .. tostring(e.equipped[1]))
check(e.equipped[18] == "item:18323:::::::", "ranged item string")
check(e.equipped[2] == nil, "empty slot left out")
check(#e.bags == 4, "four bag items")
check(e.pet and e.pet.family == "Raptor" and e.pet.name == "Snap", "pet")
check(#e.professions == 2 and e.professions[1].skillLine == 202 and e.professions[1].level == 300, "professions")
check(#e.bank == 0 and e.bankUpdated == 0, "bank empty before it opens")

-- A bag item that is not loaded keeps the last bag copy.
bags[1] = { [1] = { id = 5555, count = 1 } }
now = now + 10
fire("BAG_UPDATE_DELAYED")
fire("BAG_UPDATE_DELAYED")
check(#timers == 1, "bag spam coalesces into one rebuild")
timers[1]()
table.remove(timers, 1)
e = WoWSimsLinkDB.characters[key]
check(#e.bags == 4 and e.updated == now, "bags keep the last copy while an item is missing, the rest updates")
cached[5555] = true
flush()
check(#WoWSimsLinkDB.characters[key].bags == 5, "bags updated after the item loaded")

-- Bank
fire("PLAYER_INTERACTION_MANAGER_FRAME_SHOW", 8)
flush()
e = WoWSimsLinkDB.characters[key]
check(#e.bank == 1 and e.bank[1].item == "item:7000:::::::" and e.bank[1].count == 2 and e.bankUpdated == now, "bank read while open")
fire("PLAYER_INTERACTION_MANAGER_FRAME_HIDE", 8)
bank[6] = nil
fire("BAG_UPDATE_DELAYED")
flush()
check(#WoWSimsLinkDB.characters[key].bank == 1, "bank kept after it closed")

-- Tooltip
local lines = {}
local tooltip = {
	AddLine = function(_, text, r, g, b)
		table.insert(lines, text)
	end,
}
tooltipCall(tooltip, { id = 280020 })
check(lines[1] == "WoWSims: +31.2 DPS (Thunderhoof)", "tooltip line: " .. tostring(lines[1]))
lines = {}
tooltipCall(tooltip, { id = 1 })
check(#lines == 0, "no line for an item without an upgrade")
tooltipCall(tooltip, setmetatable({}, { __index = function() error("secret") end }))
check(#lines == 0, "a tooltip whose data raises is skipped")

-- /wsl set: put the set on, then save it as an equipment set
inCombat = true
SlashCmdList.WOWSIMSLINK("set")
check(#equipCalls == 0 and chatHas("in combat"), "refused in combat")
inCombat = false
SlashCmdList.WOWSIMSLINK("set 2")
check(#equipCalls == 0 and chatHas("there is no set 2"), "set 2 does not exist")
SlashCmdList.WOWSIMSLINK("set")
local bySlot = {}
for _, c in ipairs(equipCalls) do
	bySlot[c.slot] = c.id
end
check(bySlot[14] == 22321 and bySlot[18] == 19107, "trinket and ranged put on into their slots")
check(bySlot[5] == nil and chatHas("not in your bags, so left out: Chest"), "missing item reported")
check(#savedSets == 1 and savedSets[1].name == "WS Thunderhoof" and savedSets[1].icon == 1000000 + 19107, "saved as the equipment set WS Thunderhoof with the ranged weapon's icon")
check(chatHas('saved the equipment set "WS Thunderhoof"'), "the save is reported")
SlashCmdList.WOWSIMSLINK("set")
check(#savedSets == 1 and savedSets[1].resaved, "a second save updates the set of the same name")
check(WoWSimsLinkDB.characters[key].inboxApplied == "20261215T211405", "inboxApplied stored")
SlashCmdList.WOWSIMSLINK("sync")
check(reloads == 1, "/wsl sync reloads")
chat = {}
SlashCmdList.WOWSIMSLINK("")
check(chatHas("/wsl set") and chatHas("not been exported yet"), "/wsl help")

-- Logout writes once more, without a timer; inboxApplied survives a rebuild.
now = now + 5
fire("PLAYER_LOGOUT")
e = WoWSimsLinkDB.characters[key]
check(e.updated == now and e.inboxApplied == "20261215T211405", "logout rewrites the entry and keeps inboxApplied")

-- The next session: the same inbox id is not announced again.
chat = {}
eventFrames = {}
ns = {}
loadAddon()
WoWSimsLinkInbox = { id = "20261215T211405", characters = { [key] = { sets = { { name = "x", items = {} } } } } }
fire("PLAYER_LOGIN")
fire("PLAYER_ENTERING_WORLD", false, true)
check(#popups == 1, "an applied inbox is not announced again")
SlashCmdList.WOWSIMSLINK("")
check(chatHas("last export of this character"), "/wsl shows the last export")

say(failures == 0 and "all checks passed" or (failures .. " check(s) failed"))
if failures > 0 then
	error("harness failed")
end
