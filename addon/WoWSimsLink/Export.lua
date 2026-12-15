-- The export: this character's entry in WoWSimsLinkDB (docs/CONTRACTS.md §1).
--
-- Each section is read on its own. An item link the game has not loaded yet comes back nil; a section that meets one,
-- or talents that are not loaded yet, keeps its last good copy and the export tries again shortly. So an entry is never
-- written with half a bag or half a talent tree.
local ADDON, ns = ...

local REBUILD_DELAY = 0.5 -- seconds; bag and equipment events come in bursts
local RETRY_DELAY = 2
local MAX_RETRIES = 15

local function itemString(link)
	return link and link:match("item:[%-%d:]*")
end

-- Talent ranks of one config: TraitDefinitionID -> rank, ranks above 0 only. nil when the config's data is not loaded.
-- The tree walk follows GetForeverTalentRanks of WowSimsExporter (MIT, github.com/wowsims/exporter),
-- Flavors/Forever/Talents.lua.
local function readTalents(configID)
	local info = C_Traits.GetConfigInfo(configID)
	if not info or not info.treeIDs then
		return nil
	end
	local ranks = {}
	for _, treeID in ipairs(info.treeIDs) do
		for _, nodeID in ipairs(C_Traits.GetTreeNodes(treeID) or {}) do
			local node = C_Traits.GetNodeInfo(configID, nodeID)
			-- currentRank also counts ranks granted without spending points.
			local rank = node and (node.currentRank or node.ranksPurchased) or 0
			if rank > 0 and node.activeEntry then
				local entry = C_Traits.GetEntryInfo(configID, node.activeEntry.entryID)
				if entry and entry.definitionID then
					ranks[entry.definitionID] = rank
				end
			end
		end
	end
	return ranks
end

local function numSpecGroups()
	local fn = (C_SpecializationInfo and C_SpecializationInfo.GetNumSpecGroups) or GetNumSpecGroups
	return fn and fn() or 2
end

local function activeSpecGroup()
	return C_SpecializationInfo and C_SpecializationInfo.GetActiveSpecGroup and C_SpecializationInfo.GetActiveSpecGroup()
		or 1
end

-- groups[group] = { talents = {...} } for each spec group with a talent config. ok is false when a config exists but
-- its talents are not loaded yet.
local function readGroups()
	if not C_Traits or not C_SpecializationInfo or not C_SpecializationInfo.GetCombatConfigIDForSpecGroup then
		return nil, false
	end
	local active = activeSpecGroup()
	local groups = {}
	for group = 1, math.max(numSpecGroups(), 1) do
		local configID = C_SpecializationInfo.GetCombatConfigIDForSpecGroup(group)
		if not configID and group == active and C_ClassTalents and C_ClassTalents.GetActiveConfigID then
			configID = C_ClassTalents.GetActiveConfigID()
		end
		if configID then
			local talents = readTalents(configID)
			if not talents then
				return nil, false
			end
			groups[group] = { talents = talents }
		end
	end
	return groups, true
end

local function readProfessions()
	local list = {}
	local indexes = { GetProfessions() } -- prof1, prof2, archaeology, fishing, cooking, first aid; nil for none
	for i = 1, select("#", GetProfessions()) do
		if indexes[i] then
			local _, _, level, _, _, _, skillLine = GetProfessionInfo(indexes[i])
			if skillLine then
				table.insert(list, { skillLine = skillLine, level = level })
			end
		end
	end
	return list
end

local function requestItem(id)
	if id and C_Item and C_Item.RequestLoadItemDataByID then
		C_Item.RequestLoadItemDataByID(id)
	end
end

local function readEquipped()
	local equipped, ok = {}, true
	for slot = 1, 19 do
		local id = GetInventoryItemID("player", slot)
		if id then
			local s = itemString(GetInventoryItemLink("player", slot))
			if s then
				equipped[slot] = s
			else
				ok = false
				requestItem(id)
			end
		end
	end
	return equipped, ok
end

-- Appends every item of the given containers to list; ok is false when an item's link is not loaded yet.
local function readContainers(containers, list)
	local ok = true
	for _, bag in ipairs(containers) do
		for slot = 1, C_Container.GetContainerNumSlots(bag) or 0 do
			local info = C_Container.GetContainerItemInfo(bag, slot)
			if info then
				local link = info.hyperlink or C_Container.GetContainerItemLink(bag, slot)
				local s = itemString(link)
				if s then
					table.insert(list, { item = s, count = info.stackCount or 1 })
				elseif not link then
					ok = false
					requestItem(info.itemID)
				end
				-- A link that is not an item (a battle pet cage) is skipped.
			end
		end
	end
	return list, ok
end

local function readBags()
	local bags = {}
	for bag = 0, NUM_BAG_SLOTS or 4 do
		table.insert(bags, bag)
	end
	return readContainers(bags, {})
end

-- Forever's bank is the retail one: purchased character bank tabs (Enum.BagIndex.CharacterBankTab_1 and on), each a
-- container of its own, as Blizzard's camelot BankFrame.lua reads them. The account bank is left out.
local function bankContainers()
	if C_Bank and C_Bank.FetchPurchasedBankTabIDs and Enum.BankType then
		return C_Bank.FetchPurchasedBankTabIDs(Enum.BankType.Character) or {}
	end
	local list, first = {}, Enum.BagIndex and Enum.BagIndex.CharacterBankTab_1
	if first then
		for bag = first, first + 8 do
			table.insert(list, bag)
		end
	end
	return list
end

local function readPet()
	if not UnitExists("pet") then
		return nil
	end
	local family = UnitCreatureFamily("pet")
	if not family then
		return nil -- a unit with no creature family is no pet the sim knows
	end
	return { family = family, name = UnitName("pet") }
end

local bankOpen = false
local retries = 0
local pending = false

-- Builds the entry and writes it into WoWSimsLinkDB. Returns false when a section had to keep its last copy. A first
-- entry with a section missing waits for the retries unless force is set.
local function write(force)
	local key = ns.Key()
	local old = WoWSimsLinkDB.characters[key] or {}

	local groups, groupsOK = readGroups()
	local equipped, equippedOK = readEquipped()
	local bags, bagsOK = readBags()
	local complete = groupsOK and equippedOK and bagsOK

	local function section(value, ok, previous, fallback)
		if ok then
			return value
		end
		return previous or fallback
	end

	local bank, bankUpdated = old.bank or {}, old.bankUpdated or 0
	if bankOpen then
		local list, ok = readContainers(bankContainers(), {})
		if ok then
			bank, bankUpdated = list, GetServerTime()
		else
			complete = false
		end
	end

	if not complete and not old.updated and not force then
		return false
	end

	local _, class = UnitClass("player")
	local _, race = UnitRace("player")
	WoWSimsLinkDB.characters[key] = {
		name = UnitName("player"),
		realm = ns.Realm(),
		region = GetCurrentRegionName and GetCurrentRegionName() or "",
		realmID = GetRealmID and GetRealmID() or 0,
		class = class,
		race = race,
		faction = UnitFactionGroup("player"),
		level = UnitLevel("player"),
		guild = GetGuildInfo("player") or "",
		updated = GetServerTime(),
		activeGroup = activeSpecGroup(),
		groups = section(groups, groupsOK, old.groups, {}),
		professions = readProfessions(),
		equipped = section(equipped, equippedOK, old.equipped, equipped),
		bags = section(bags, bagsOK, old.bags, bags),
		bank = bank,
		bankUpdated = bankUpdated,
		pet = readPet(),
		inboxApplied = old.inboxApplied or "",
	}
	return complete
end

local function run()
	pending = false
	if write(retries >= MAX_RETRIES) then
		retries = 0
	elseif retries < MAX_RETRIES then
		retries = retries + 1
		ns.RequestExport(RETRY_DELAY)
	end
end

-- Coalesces every request in the next few moments into one rebuild.
function ns.RequestExport(delay)
	if pending or not WoWSimsLinkDB then
		return
	end
	pending = true
	C_Timer.After(delay or REBUILD_DELAY, run)
end

local function request()
	ns.RequestExport()
end

ns.On("PLAYER_ENTERING_WORLD", function()
	retries = 0
	request()
end)
for _, event in ipairs({
	"PLAYER_EQUIPMENT_CHANGED",
	"BAG_UPDATE_DELAYED",
	"TRAIT_CONFIG_UPDATED",
	"ACTIVE_COMBAT_CONFIG_CHANGED",
	"ACTIVE_TALENT_GROUP_CHANGED",
	"PLAYER_LEVEL_UP",
	"SKILL_LINES_CHANGED",
	"PLAYER_GUILD_UPDATE",
}) do
	ns.On(event, request)
end
ns.On("UNIT_PET", function(_, unit)
	if unit == "player" then
		request()
	end
end)

local function openBank()
	bankOpen = true
	request()
end
-- The bank is read once more while it is still open, so a change just before closing is kept.
local function closeBank()
	if bankOpen then
		write()
	end
	bankOpen = false
end
ns.On("BANKFRAME_OPENED", openBank)
ns.On("BANKFRAME_CLOSED", closeBank)
-- The retail bank opens through the interaction manager; the BANKFRAME events may not fire there.
local BANKER = Enum.PlayerInteractionType and Enum.PlayerInteractionType.Banker
if BANKER then
	ns.On("PLAYER_INTERACTION_MANAGER_FRAME_SHOW", function(_, kind)
		if kind == BANKER then
			openBank()
		end
	end)
	ns.On("PLAYER_INTERACTION_MANAGER_FRAME_HIDE", function(_, kind)
		if kind == BANKER then
			closeBank()
		end
	end)
end
ns.On("PLAYERBANKSLOTS_CHANGED", function()
	if bankOpen then
		request()
	end
end)

-- The game saves WoWSimsLinkDB right after this event, so the last rebuild runs now, without a timer.
ns.On("PLAYER_LOGOUT", function()
	if WoWSimsLinkDB then
		write(true)
	end
end)
