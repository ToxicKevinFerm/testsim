-- Results from WoWSims Desktop: WoWSimsLinkInbox, which Inbox.lua holds (docs/CONTRACTS.md §2).
-- Item upgrades go into item tooltips; a gear set is announced once per session and put on with /wsl equip.
local ADDON, ns = ...

local LINE_R, LINE_G, LINE_B = 0.4, 0.73, 1 -- light blue
local SLOT_NAMES = {
	"Head", "Neck", "Shoulder", "Shirt", "Chest", "Waist", "Legs", "Feet", "Wrist", "Hands",
	"Finger 1", "Finger 2", "Trinket 1", "Trinket 2", "Back", "Main Hand", "Off Hand", "Ranged", "Tabard",
}

local function inbox()
	local box = WoWSimsLinkInbox
	if type(box) ~= "table" or type(box.characters) ~= "table" then
		return nil
	end
	return box
end

local function results()
	local box = inbox()
	local mine = box and box.characters[ns.Key()]
	return type(mine) == "table" and mine or nil, box
end

local function plain(v)
	if v ~= nil and issecretvalue and issecretvalue(v) then
		return nil
	end
	return v
end

-- The item id behind a tooltip, or nil. Reading a secret value must not raise, so every read is guarded.
local function tooltipItemID(tooltip, data)
	local ok, id = pcall(function()
		return plain(data and data.id)
	end)
	if ok and type(id) == "number" then
		return id
	end
	if tooltip and tooltip.GetItem then
		local got, _, link = pcall(tooltip.GetItem, tooltip)
		link = got and plain(link)
		if type(link) == "string" then
			return tonumber(link:match("item:(%d+)"))
		end
	end
	return nil
end

local function addUpgradeLine(tooltip, data)
	local mine = results()
	if not mine or type(mine.upgrades) ~= "table" then
		return
	end
	local id = tooltipItemID(tooltip, data)
	local up = id and mine.upgrades[id]
	if type(up) ~= "table" or type(up.dps) ~= "number" then
		return
	end
	local text = ("WoWSims: %+.1f DPS"):format(up.dps)
	if up.source and up.source ~= "" then
		text = text .. " (" .. up.source .. ")"
	end
	tooltip:AddLine(text, LINE_R, LINE_G, LINE_B)
end

if TooltipDataProcessor and TooltipDataProcessor.AddTooltipPostCall and Enum.TooltipDataType then
	TooltipDataProcessor.AddTooltipPostCall(Enum.TooltipDataType.Item, addUpgradeLine)
else
	GameTooltip:HookScript("OnTooltipSetItem", function(tooltip)
		addUpgradeLine(tooltip, nil)
	end)
end

-- The entry this character's inboxApplied goes into. The export may not have written one yet.
local function entry()
	local key = ns.Key()
	local e = WoWSimsLinkDB.characters[key]
	if not e then
		e = {}
		WoWSimsLinkDB.characters[key] = e
	end
	return e
end

local function hasSets(mine)
	return mine and type(mine.sets) == "table" and #mine.sets > 0
end

function ns.ResultsSummary()
	local mine, box = results()
	if not mine then
		return
	end
	if mine.dps then
		ns.Print("%.1f DPS on %s (%s), from %s", mine.dps, mine.fight or "?", mine.spec or "?", box.id or "?")
	end
	if hasSets(mine) then
		for i, set in ipairs(mine.sets) do
			print(("  %d. %s"):format(i, set.name or "?"))
		end
	end
end

local announced = false
ns.On("PLAYER_ENTERING_WORLD", function()
	if announced then
		return
	end
	announced = true
	local mine, box = results()
	if hasSets(mine) and box.id ~= entry().inboxApplied then
		ns.Print("a gear set for %s is ready. /wsl equip", mine.fight or mine.sets[1].name or "you")
	end
end)

function ns.EquipSet(n)
	local mine, box = results()
	if not hasSets(mine) then
		ns.Print("no gear set from WoWSims Desktop for this character.")
		return
	end
	local set = mine.sets[n]
	if type(set) ~= "table" or type(set.items) ~= "table" then
		ns.Print("there is no set %d; there are %d.", n, #mine.sets)
		return
	end
	if ns.InCombat() then
		ns.Print("can't change gear in combat.")
		return
	end

	local equip = (C_Item and C_Item.EquipItemByName) or EquipItemByName
	local changed, missing = 0, {}
	-- Slots in order, so the main hand goes on before the off hand and a two-hander's swap comes first.
	for slot = 1, 19 do
		local id = tonumber(set.items[slot])
		if id and GetInventoryItemID("player", slot) ~= id then
			if C_Item.GetItemCount(id) > 0 then
				equip(id, slot)
				changed = changed + 1
			else
				table.insert(missing, SLOT_NAMES[slot])
			end
		end
	end

	entry().inboxApplied = box.id or ""
	ns.Print("%s: %d item(s) put on.", set.name or ("set " .. n), changed)
	if #missing > 0 then
		ns.Print("not in your bags: %s.", table.concat(missing, ", "))
	end
end
