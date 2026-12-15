-- WoWSims Link core: the saved table, the event frame and the /wsl command.
--
-- The game writes WoWSimsLinkDB to disk only on /reload, logout or exit; WoWSims Desktop reads it from there. The app
-- writes its results into Inbox.lua, which the game reads again on the next /reload. docs/CONTRACTS.md holds both
-- formats.
local ADDON, ns = ...

ns.VERSION = "0.1.0"
ns.FORMAT = 1

local PREFIX = "|cff66bbffWoWSims:|r "

function ns.Print(fmt, ...)
	print(PREFIX .. (select("#", ...) > 0 and fmt:format(...) or fmt))
end

-- The realm's name. GetRealmName() answers "" on Forever, so the normalized name and the player's full name are
-- tried too; "" when none answers, and the app reads the realm from the WTF folder instead.
function ns.Realm()
	local candidates = {
		GetRealmName and GetRealmName(),
		GetNormalizedRealmName and GetNormalizedRealmName(),
		UnitFullName and select(2, UnitFullName("player")),
	}
	for _, realm in ipairs(candidates) do
		if type(realm) == "string" and realm ~= "" and not (issecretvalue and issecretvalue(realm)) then
			return realm
		end
	end
	return ""
end

-- realm .. "/" .. name, the key of this character in both files.
function ns.Key()
	return ns.Realm() .. "/" .. UnitName("player")
end

function ns.Entry()
	return WoWSimsLinkDB.characters[ns.Key()]
end

local function initDB()
	if type(WoWSimsLinkDB) ~= "table" then
		WoWSimsLinkDB = {}
	end
	local db = WoWSimsLinkDB
	db.format = ns.FORMAT
	db.addonVersion = ns.VERSION
	if type(db.characters) ~= "table" then
		db.characters = {}
	end
	-- The entry as the last /reload or logout saved it: what WoWSims Desktop can read now.
	local entry = db.characters[ns.Key()]
	ns.savedUpdated = entry and entry.updated or nil
end

-- Event dispatch: modules add handlers with ns.On(event, fn); every handler of an event runs in the order added.
local frame = CreateFrame("Frame")
local handlers = {}

function ns.On(event, fn)
	if not handlers[event] then
		handlers[event] = {}
		frame:RegisterEvent(event)
	end
	table.insert(handlers[event], fn)
end

frame:SetScript("OnEvent", function(_, event, ...)
	for _, fn in ipairs(handlers[event]) do
		fn(event, ...)
	end
end)

-- PLAYER_LOGIN runs initDB before any other handler: Core.lua loads first, so its handler is first in the list.
ns.On("PLAYER_LOGIN", initDB)

function ns.InCombat()
	local inCombat = InCombatLockdown or (C_RestrictedActions and C_RestrictedActions.InCombatLockdown)
	return inCombat and inCombat() or false
end

function ns.Sync()
	ReloadUI()
end

local function help()
	ns.Print("v%s", ns.VERSION)
	print("  /wsl sync - reload the UI so WoWSims Desktop sees this character now")
	print("  /wsl set [n] - put on gear set n from WoWSims Desktop and save it as an equipment set (default 1)")
	if ns.savedUpdated then
		ns.Print("last export of this character: %s", date("%Y-%m-%d %H:%M", ns.savedUpdated))
	else
		ns.Print("this character has not been exported yet: /wsl sync")
	end
	if ns.ResultsSummary then
		ns.ResultsSummary()
	end
end

SLASH_WOWSIMSLINK1 = "/wsl"
SlashCmdList.WOWSIMSLINK = function(msg)
	local cmd, arg = strtrim(msg or ""):lower():match("^(%S*)%s*(.-)$")
	if cmd == "sync" then
		ns.Sync()
	elseif cmd == "set" or cmd == "equip" then
		ns.CreateSet(tonumber(arg) or 1)
	else
		help()
	end
end
