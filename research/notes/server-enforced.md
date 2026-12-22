# Server-Enforced Authority — what the client CANNOT decide

The server owns every fact other players/economy care about. Client can *request*,
*report*, and *display* — the server validates all of it.

## Identity & access

- **Auth**: `MSG_USER_AUTHEN_V3`/`MSG_USER_VALIDATE` + `SteamAuthTicket` — credentials
  are server-checked; `PassKey3` session key comes from server
- **Subscription**: `MSG_CHECKSUBSCRIPTION`, `PayingUser` — membership is server-flagged
- **CSR/admin**: `m_accountIsCSR`, `m_isAdministrator`, `ReqIsCSR`, `CSRAccessPassList`
  — set by server at login; every `MSG_CSR*`/`MSG_COMBATCHEAT` re-checked
- **Bans**: `BanAccount`/`MachineBan`/`AccountBan`/`BanTime`/`MSG_BAN_RSP` — server-side
- **Admit**: `MSG_USER_ADMIT_IND` — server admits you to the game, not the client

## Economy & inventory truth

- Crowns/ledger: `MSG_CSRCrownBalance`, `EarnCrowns*` flows — balances on server
- Shop/auction: `CrownShop*`, `MSG_AUCTIONREQUESTBANK`, `AuctionHouseWindow` — all requests
- Inventory/bank/equipment state: every `MSG_MOVE*`/`MSG_ADDITEMREQUEST`/`MSG_BANKDELETE`
  is validated; client-side edits only change what *you see*
- Mail/gifts: `MSG_CHECK_MAIL`, `MSG_DELETE_GIFT`, `MSG_CSR_MAIL_DATA`

## Combat outcome

- Server computes duel state, pips, health, stats, damage, victory
  (`MSG_DUEL`, `MSG_COMBATHAND/PIPS/HEALTH/STATS/ACTIONS/MATCHRESULT/PHASE` all S→C)
- `CombatResolver` source is shared but *server instance is authoritative*
- `MSG_COMBATVICTORY` = client says "I'm done" not "I won" — `MSG_COMBATMATCHRESULT` decides

## World truth

- Object spawn/despawn: `MSG_ADDOBJECT`/`MSG_DELETEOBJECT` S→C
- Zone/teleport acceptance: `MSG_MB_TELEPORT`, `MSG_ATTACHFAILED`, `MSG_EXITCONFIRMTELEPORT`
- Quest state: `QuestMessages` + `MSG_DEBUGQUESTDATA` — server owns goals/completion
  (`MSG_ACCEPTQUESTBOGUS` exists specifically to catch bogus quest acceptance)
- Chat routing: `MSG_CHANNELCHAT`, `MSG_BUDDY*` — chat server relays + filters
  (`ChatMenu` config is display only)

## Cheat adjudication

- `LOG_CHEAT_DETECTION`, `LOG_RAIDCHEAT`, `BGS_Cheater`, `In Cheater Pool` — the
  client *reports*, the **server judges + bans** (`BanAccount`/`MachineBan`)
- `MSG_CLIENT_ERROR`, `MSG_CLIENT_PROCESS_TERMINATED`, `MSG_CLIENT_DISCONNECT` —
  the server is told about client lifecycle/errors

## Net effect

Anything that affects *other players, your persistent inventory, currency,
progress, leaderboard, or enforcement* is server-decided. Client control gets you:
self-view, self-motion, scripts, dev UIs, local files, request *shaping*, and
read access to every piece of game data — not server truth.
