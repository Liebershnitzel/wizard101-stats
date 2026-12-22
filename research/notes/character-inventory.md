# Character, Inventory & Economy-adjacent — client authority analysis

## Verdict: **[server-validated]** — client requests, server owns truth

## Wire surface (GameMessages svc 5 / WizardMessages svc 12 / PetMessages svc 9)

Client→server *requests* (server validates every one):

- Inventory: `MSG_ADDITEMREQUEST`, `MSG_INVENTORYBEHAVIOR_REMOVEITEM`,
  `MSG_COMBINEINVENTORYITEMS`, `MSG_MOVEINVTOBANK`, `MSG_MOVEBANKTOINV`,
  `MSG_MOVEBANKTOBANK`, `MSG_BANKDELETE`, `MSG_MOVEEQUIPMENTSET`,
  `MSG_MOVEGEARFROMGEARVAULT`, `MSG_MOVEFROMATTIC`,
  `MSG_SHAREDBANKDELETEREAGENTORPETSNACK`, `MSG_DELIVERYINVOICETRANSFEROBJECTSFROMSTORAGETOBANK`
- Equipment/gear: `MSG_EQUIP...`, `-E <EquipmentID>` CLI (with `-T`)
- Stats: `MSG_CHECKSUBSCRIPTION`, `MSG_REQUESTSERVERLIST`
- Quests: `MSG_ACCEPTQUEST`, `MSG_ACCEPTQUESTBOGUS` ("accept a quest that was only
  offered through a CSR message"!), `MSG_DEBUGQUESTDATA`, QuestMessages.xml svc 52
- Mail/gifts: `MSG_CHECK_MAIL`, `MSG_DELETE_GIFT`, `MSG_CSR_MAIL_DATA`

## Local caches (client-readable/writable — display only)

| File | Contents | Control |
|---|---|---|
| `Data/GameData/CharacterRegistry/<acct>.xml` | `m_finishedTips` GID list (tutorial tips completed), client-persisted | **[client]** — reset/skip tips by editing |
| `Data/GameData/ObjectCache/` | cached deserialized objects | [client] local cache |
| `config.xml` `LastPlayer` GID | last character selected | [client] |
| `preferences.xml` | account prefs | [client] |

## Templates = the game's data model (all client-readable)

`m_*` serialized fields define every entity. Relevant to inventory/character:
`MasterCharacterTemplate`, `BadgeDescription/List`, `BoosterPackDescription`,
`JewelSocketBehaviorBase`, `battleDeckDescription`, `battleCardsDescription`,
`GuildMuseumGalleryInfo`, `CombatGardeningXPEffect`, `CastleMagicBehaviorBase`,
`TutorialLogBehaviorBase` — all in `Wizard101\Common\WizardCommon` (shared w/ server).
The `-X` flag dumps the whole class schema.

## Crown shop / commerce → server ledger

`CrownShop*` windows, `PeriodicItemsManager`, `PermShopItemManager`,
`MSG_AUCTIONREQUESTBANK`, `MSG_AuctionHouseCSRMessage`, `MSG_CSRCrownBalance`,
`EarnCrowns*` flows — all *requests*; balances live server-side. `MSG_CSREditCharacter`
shows the CSR path for editing characters (gated).

## What's actually client-controllable here

- **Display**: every inventory/char window is local UI — lie to yourself freely
- **Tutorial/quest-helper state**: `CharacterRegistry` tips, `QuestHelperEnabled` config
- **Request shaping**: you *compose* the add/move/delete requests — server rejects invalid
- **Local templates**: edit `ActionList.xml`/`ActionGroups.xml`/wad XMLs to change
  what the client *thinks* items do (cosmetic unless server also honors it)
