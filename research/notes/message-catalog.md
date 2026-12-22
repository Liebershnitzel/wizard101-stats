# Protocol Message Catalog

967 messages with shipped definitions (from `Root.wad` + PatchClient XMLs), plus 1173 additional `MSG_*` names referenced in the binary only.

Direction is inferred from `_MsgDescription` text (`?` = unstated).

## Protocol services

| File | ServiceID | Type | Description |
|---|---|---|---|
| AISClientMessages.xml | 19 | AISCLIENT | All Anti-Indulgence System Messages To/From the Client |
| BaseMessages.xml | 1 | SYSTEM | All Common System Messages - Not Game Messages |
| CantripsMessages.xml | 57 | CantripsMessages | Messages for Cantrips |
| CatchAKeyMessages.xml | 54 | MG3_MESSAGES | Messages for MG3 MinigameWindow Mini-Game |
| ChooChooZooMessages.xml | 45 | MG4_MESSAGES | Messages for MG4 MinigameWindow Mini-Game |
| ConcentrationMessages.xml | 42 | MG1_MESSAGES | Messages for MG1 MinigameWindow Mini-Game |
| DoodleDougMessages.xml | 41 | DOODLEDOUG_MESSAGES | Messages for all DoodleDoug minigames |
| Dueling_DiegoMessages.xml | 47 | MG6_MESSAGES | Messages for MG6 MinigameWindow Mini-Game |
| ExtendedBaseMessages.xml | 2 | EXTENDEDBASE | Lower level messages for passing DML and RAW string |
| GameMessages.xml | 5 | GAME | Game Messages |
| HotShotsMessages.xml | 43 | MG2_MESSAGES | Messages for MG2 MinigameWindow Mini-Game |
| HousingMessages.xml | 50 | WIZARDHOUSING | Wizard Housing Messages |
| LoginMessages.xml | 7 | LOGIN | Login Server Messages |
| MoveBehaviorMessages.xml | 15 | MOVEBEHAVIOR | MoveBehavior Messages |
| PatchMessages.xml | 8 | PATCH | Patch Server Messages |
| PetMessages.xml | 9 | PET | Pet Messages |
| PhysicsBehaviorMessages.xml | 16 | PHYSICS | PhysicsBehavior Messages |
| PotionMotionMessages.xml | 46 | MG5_MESSAGES | Messages for MG5 MinigameWindow Mini-Game |
| QuestMessages.xml | 52 | QUEST_MESSAGES | Messages related to questing |
| ScriptDebuggerMessages.xml | 10 | SCRIPT | Script Debugger Messages |
| ShockALockMessages.xml | 44 | MG3_MESSAGES | Messages for MG3 MinigameWindow Mini-Game |
| SkullRidersMessages.xml | 40 | SKULLRIDERS_MESSAGES | Messages for all SkullRiders minigames |
| SoblocksMessages.xml | 25 | SOBLOCKS_MESSAGES | Messages for all Soblocks minigames |
| TestManagerMessages.xml | 11 | TESTMANAGER | Test Manager Server Messages |
| WizCombatMessages.xml | 51 | DOODLEDOUG_MESSAGES | Messages for all DoodleDoug minigames |
| WizardMessages.xml | 12 | WIZARD | Wizard Messages |

## AISClientMessages.xml (1 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_AISMESSAGE` | ? | ? | Send message to client |

## BaseMessages.xml (2 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| 1 | `MSG_PING` | ? | 0 | PING request. |
| 2 | `MSG_PING_RSP` | ? | 0 | PING response. |

## CantripsMessages.xml (18 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_BENEFICIALLUCKUPDATE` | ? | ? | Update the displayed luck for a benefical object |
| ? | `MSG_CANCELINVISIBLITY` | ? | ? | Cancel Invisibility effect |
| ? | `MSG_CANTRIPAFFECTEDPLAYER` | S→C | ? | Server tells client to play affected by cantrip effect |
| ? | `MSG_CANTRIPENDLOOP` | S→C | ? | Server tells client to stop looping animation |
| ? | `MSG_CANTRIPLEVELUP` | ? | ? | This player has gained a new cantrip level |
| ? | `MSG_CANTRIPNOAGGRO` | S→C | ? | Server tells client to play the no aggro effect |
| ? | `MSG_CANTRIPSIGILSPELL` | ? | ? | Tell the client a sigil spell was cast |
| ? | `MSG_CANTRIPSRESPONSE` | ? | ? | Tell the client the energy spent or if there is not enough |
| ? | `MSG_CANTRIPSRESPONSEERROR` | ? | ? | Tell the client about a cantrip problem |
| ? | `MSG_CANTRIPSSPELLCAST` | ? | ? | Client requested a cantrips spell cast |
| ? | `MSG_CANTRIPTUTORIALEFFECT` | S→C | ? | Server tells client to play cantrip tutorial effect |
| ? | `MSG_CASTEFFECT` | ? | ? | Tell the client to cast an effect. If there are more than one, pick one at random. |
| ? | `MSG_CASTRITUAL` | ? | ? | Ask the player to select a ritual target |
| ? | `MSG_CONTROLVISIBLITY` | ? | ? | Server controls objects visibility |
| ? | `MSG_ENTERBENEFICIALOBJECT` | ? | ? | Local player is entering a benefical object range |
| ? | `MSG_EXITBENEFICIALOBJECT` | ? | ? | Local player is exiting a benefical object range |
| ? | `MSG_UPDATECANTRIPXP` | ? | ? | The player has changed cantrip xp or cantrip level |
| ? | `MSG_UPDATERITUALOBJECT` | ? | ? | Server updates a ritual target |

## ChooChooZooMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_MG4_CONNECT` | ? | ? |  |
| ? | `MSG_MG4_MOVED` | ? | ? |  |
| ? | `MSG_MG4_REWARDS` | ? | ? |  |

## ConcentrationMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_MG1_CONNECT` | ? | ? |  |
| ? | `MSG_MG1_MOVED` | ? | ? |  |
| ? | `MSG_MG1_REWARDS` | ? | ? |  |

## DoodleDougMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_DOODLEDOUG_CONNECT` | ? | ? |  |
| ? | `MSG_DOODLEDOUG_MOVED` | ? | ? |  |
| ? | `MSG_DOODLEDOUG_REWARDS` | ? | ? |  |

## Dueling_DiegoMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_MG6_CONNECT` | ? | ? |  |
| ? | `MSG_MG6_MOVED` | ? | ? |  |
| ? | `MSG_MG6_REWARDS` | ? | ? |  |

## ExtendedBaseMessages.xml (6 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_CUSTOMDICT` | ? | ? | Custom Dictionary Message - Prep for CUSTOMRECORD |
| ? | `MSG_CUSTOMRECORD` | ? | ? | Custom Record Message (using format specified by CUSTOMDICT) |
| ? | `MSG_FORCE_DISCONNECT` | ? | ? | The server is forcing the player to disconnect. |
| ? | `MSG_RAWRECORD` | ? | ? | DMLRecord streamed with dynamic structure. |
| ? | `MSG_RAW_TEXT` | ? | ? | Raw Text Message. |
| ? | `MSG_SERVERMESSAGE` | ? | ? | A generic messaging service. |

## GameMessages.xml (253 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_ADCLICKTHROUGH` | C→S | ? | Client informing the server of an ad click through |
| ? | `MSG_ADDEFFECT` | ? | ? | A new game effect is being added to the game object. |
| ? | `MSG_ADDITEMREQUEST` | ? | ? | Request to add an item to the players inventory. |
| ? | `MSG_ADDOBJECT` | ? | ? | Informs a client to create an already-existing game object at a particular location. |
| ? | `MSG_ADDPARTICLE` | ? | ? | Play a particle |
| ? | `MSG_ADDZONETIMER` | ? | ? | Notify client that it's subscribed to a zone timer. |
| ? | `MSG_ATTACH` | ? | 1 | Attach a socket to a game object. |
| ? | `MSG_ATTACHFAILED` | ? | ? | Client needs to fallback to its previous location. |
| ? | `MSG_AUCTIONHOUSEUPDATE` | ? | ? | Information to forward to all zone servers |
| ? | `MSG_BADGES` | ? | ? | We don't need no stinkin badges! |
| ? | `MSG_BAN_RSP` | ? | ? | Message to notify the client that the ban was successful |
| ? | `MSG_BESTFRIEND` | ? | ? | Changing best friend on a buddy. |
| ? | `MSG_BLACKBALL` | ? | ? | Reporting a player as a problem child |
| ? | `MSG_BUDDYDROP` | ? | ? | Drop Buddy from list. |
| ? | `MSG_BUDDYENTRY` | ? | ? | Another entry my buddy list. |
| ? | `MSG_BUDDYLISTCOMPLETE` | ? | ? | Done sending your buddy list. |
| ? | `MSG_BUDDYREQUESTACCEPT` | ? | ? | Player B confirms player A's request, which is handled on both zone and chat servers. |
| ? | `MSG_BUDDYREQUESTACCEPTFWD` | ? | ? | Player B confirms player A's request, which is handled on both zone and chat servers. |
| ? | `MSG_BUDDYREQUESTADD` | ? | ? | Will you be my Buddy?? (Or cancellation of said request) |
| ? | `MSG_BUDDYREQUESTADDFWD` | S→C | ? | The chat server has routed the ADD request to the proper zone server |
| ? | `MSG_BUDDYREQUESTDENY` | ? | ? | I won't be your buddy :( |
| ? | `MSG_BUDDYREQUESTDENYFWD` | S→C | ? | The chat server has routed the DENY request to the proper zone server |
| ? | `MSG_BUDDYREQUESTDROP` | ? | ? | Request Drop Buddy from list. |
| ? | `MSG_BUDDYREQUESTERROR` | ? | ? | Error occured while trying to add buddy. |
| ? | `MSG_BUDDYREQUESTLIST` | ? | ? | Ask the chat server for your buddy and ignore lists. |
| ? | `MSG_BUDDYSTATS` | ? | ? | Requesting or sending wizard specific buddy information. Buddy ID is an object ID. |
| ? | `MSG_BUDDYSTATUSUPDATE` | ? | ? | Status update for one of your buddies. |
| ? | `MSG_BUGREPORT` | ? | ? | Message to send a bug report to the server |
| ? | `MSG_BUGSUBMITRESPONSE` | ? | ? | Message to send a bug report to the server |
| ? | `MSG_CHANNELCHAT` | ? | ? | Server-initiated channel chat response - send from SourceName |
| ? | `MSG_CHANNELSUBSCRIPTION` | ? | ? | Let the client know what channels they belong to. |
| ? | `MSG_CHATDIAGNOSTICS` | ? | ? | Sending information on your player on the chat server |
| ? | `MSG_CHATERROR` | ? | ? | Some sort of error from the chat server |
| ? | `MSG_CHECKSUBSCRIPTION` | C→S | ? | Client asking the server if his membership status has changed. |
| ? | `MSG_CHECK_MAIL` | C→S | ? | Message from client to zone server to initiate a mail check |
| ? | `MSG_CLIENTMOVE` | C→S | ? | A move update for a mobile, transferred from client to server. |
| ? | `MSG_CLIENTMOVESTATE` | ? | ? | A client is changing its movement state |
| ? | `MSG_CLIENTNOTIFYTEXT` | ? | ? | Send the client text (and possibly madlibs) to display in the HUD |
| ? | `MSG_CLIENTTUTORIALEVENT` | S→C | ? | Server sending an event for the tutorial to respond to |
| ? | `MSG_CLIENT_DISCONNECT` | ? | ? | The client is telling the server that it's logging out |
| ? | `MSG_CLIENT_ERROR` | ? | ? | Loggable error notification from the client. |
| ? | `MSG_CLIENT_PROCESS_TERMINATED` | ? | ? | A client process has terminated. |
| ? | `MSG_COMBINEINVENTORYITEMS` | ? | ? | Player request to combine two items |
| ? | `MSG_COMMAND` | ? | ? | Command Processor Message. |
| ? | `MSG_COMMANDRESULT` | ? | ? | Command Processor Message. |
| ? | `MSG_COMPANIONEFFECTS` | ? | ? | List of game effects and the NPC template ID who provided them |
| ? | `MSG_CORE_EMOTE` | ? | ? | Client notifies that the player is requesting to perform an emote. |
| ? | `MSG_CREATECHANNELRESPONSE` | ? | ? | Server response for channel creation |
| ? | `MSG_CREATE_SESSION` | ? | ? | Message sent by the client to create a session. |
| ? | `MSG_CSRBANKITEMS` | ? | ? | Message to CSR abut edit characters bank |
| ? | `MSG_CSRBANKITEMSDONE` | ? | ? | Message to CSR abut edit characters bank |
| ? | `MSG_CSREDITCHARACTER` | S→C | ? | Server sending CSR data to client |
| ? | `MSG_CSREDITCHARACTERFAILED` | S→C | ? | Server sending failed ack back to client |
| ? | `MSG_CSRFINISHEDHOUSE` | ? | ? | Loggable error notification from the client. |
| ? | `MSG_CSRSEARCHLIST` | ? | ? | The server is trasnmitting a list of items resulting from a search, where StartEnd = 1 for start, 2 for end, 0 |
| ? | `MSG_CSR_MAIL_DATA` | ? | ? | Contains a serialized MailDataList object requested by CSR |
| ? | `MSG_CSR_RECEIVE_GIFTS` | ? | ? | Sent by server to csr client |
| ? | `MSG_DEBUGDELETEALLOBJECTS` | ? | ? | Debug message for deleting all housing objects. |
| ? | `MSG_DELETEOBJECT` | ? | ? | Special variation for a custom despawn of a game object. |
| ? | `MSG_DELETE_GIFT` | ? | ? | Sent by the client to delete a gift w/o  redeeming. Returned from server as confirmation. |
| ? | `MSG_DIRECTEDCHAT` | ? | ? | Server-initiated directed chat response - send from SourceName |
| ? | `MSG_DIRECTEDCHATBYNAMERESPONSE` | S→C | ? | Response for MSG_REQUESTDIRECTEDCHATBYNAME to inform client of target GID |
| ? | `MSG_DIRECTEDCHATFAIL` | ? | ? | Server to Client, this player can not receive chats right now |
| ? | `MSG_DIRECTEDQUICKCHAT` | ? | ? | Server-initiated directed quickchat response - sent from SourceName |
| ? | `MSG_DIRECTEDQUICKCHATEXT` | ? | ? | Server-initiated directed quickchat response for messages that use extended format - send to all in range of p |
| ? | `MSG_DISCONNECT_AFK` | ? | ? | Telling the client that its being disconnected. |
| ? | `MSG_DOWNLOADBROWSER` | ? | ? | The server is telling the client to queue some packages for download |
| ? | `MSG_DOWNLOADPACKAGE` | ? | ? | The server is telling the client to queue some packages for download |
| ? | `MSG_DOWNLOADPACKAGEELEMENT` | ? | ? | The server is telling the client to queue some package elements for download |
| ? | `MSG_DYNAMODBEHAVIOR_UPDATEMODS` | ? | ? | Various orders to add/remove dynamic mods |
| ? | `MSG_DYNAMODDUMP` | S→C | ? | The server sends the client the zoneids for the members of the player's party |
| ? | `MSG_ENTERSTATE` | ? | ? | The object in question has entered the new state. |
| ? | `MSG_EQUIPITEM` | ? | ? | Client request to equip an inventory item. Server reply for confirmation |
| ? | `MSG_EQUIPMENTBEHAVIOR_EQUIPITEM` | ? | ? | Item slotted in an equipment slot |
| ? | `MSG_EQUIPMENTBEHAVIOR_PUBLICEQUIPITEM` | ? | ? | Item slotted in an equipment slot (sent to everyone) |
| ? | `MSG_EQUIPMENTBEHAVIOR_PUBLICUNEQUIPITEM` | ? | ? | Item unslotted from equipment (sent to everyone) |
| ? | `MSG_EQUIPMENTBEHAVIOR_UNEQUIPITEM` | ? | ? | Item unslotted from equipment |
| ? | `MSG_FEEDINVENTORYITEM` | ? | ? | Item Fed To Pet |
| ? | `MSG_FIND_SESSIONS` | ? | ? | Message sent by the client to find sessions. |
| ? | `MSG_FIND_SESSION_PLAYERS` | ? | ? | Message sent by the client to find all players in a session. |
| ? | `MSG_GENERICGAME` | ? | ? | A generic game message for use in scripted games development. |
| ? | `MSG_GETLADDER` | ? | ? | Message sent by the client to request ladder information for a player. |
| ? | `MSG_GET_RANKINGS` | ? | ? | Message sent by the client to request ranking data for a game. |
| ? | `MSG_GIFT_REDEEMED` | ? | ? | Sent by the server to confirm that a gift has been redeemed. |
| ? | `MSG_GOTOPLAYER` | ? | ? | Request to teleport to the position of a given player. |
| ? | `MSG_GOTOPLAYERRESP` | ? | ? | Response to a goto player request. |
| ? | `MSG_HARASSMENTREPORT` | ? | ? | Message to notify the client that he has been reported |
| ? | `MSG_IGNOREADD` | ? | ? | Adding someone to ignore list. |
| ? | `MSG_IGNOREDROP` | ? | ? | Drop Buddy from list. |
| ? | `MSG_IGNORELIST` | ? | ? | Sending down the ignore list as a blob. |
| ? | `MSG_INTERACTOBJECT` | ? | ? | Client clicking on an object |
| ? | `MSG_INTERACTOPTION` | ? | ? | Tell server to interact with an interactable |
| ? | `MSG_INVENTORYBEHAVIOR_ADDITEM` | ? | ? | Item added to a player's inventory |
| ? | `MSG_INVENTORYBEHAVIOR_REMOVEITEM` | ? | ? | Item removed from a player's inventory |
| ? | `MSG_INVENTORYBEHAVIOR_TRADEITEM` | ? | ? | Set the trading state of an item |
| ? | `MSG_INVITEFRIEND` | ? | ? | Sends information to the server so one can send email to invite a person to play the game. |
| ? | `MSG_INVITE_RESPONSE` | ? | ? | Sent by the server in response to an invite request. |
| ? | `MSG_JOINCHANNELRESPONSE` | ? | ? | Server response for joining a channel |
| ? | `MSG_JOIN_SESSION` | ? | ? | Message sent by the client to join a session. |
| ? | `MSG_JUMP` | ? | ? | Instruction to the server to jump |
| ? | `MSG_KILL_CLIENT_PROCESS` | ? | ? | Kills a process on the client, as directed by the server. |
| ? | `MSG_LADDER` | ? | ? | Message sent by the server in response to the MSG_GETLADDER. |
| ? | `MSG_LEAVECHANNELRESPONSE` | ? | ? | Server response for leaving a channel |
| ? | `MSG_LEAVEHOUSINGLOT` | ? | ? | Tells the server that a player wants to leave a housing lot. |
| ? | `MSG_LEAVESERVICERANGE` | S→C | ? | Informing the client he left the service range |
| ? | `MSG_LEAVESTATE` | ? | ? | The object in question has left the state. |
| ? | `MSG_LOADSAVEOBJECTS` | ? | ? | Debug message for loading and saving housing objects. |
| ? | `MSG_LOGINCOMPLETE` | S→C | ? | Sent to the client when login is finished, informs it of its GID and initial location. |
| ? | `MSG_MAIL_DATA` | ? | ? | Contains a serialized MailDataList object |
| ? | `MSG_MARK_LOCATION` | ? | ? | Tell server that player wishes to mark the current location for a future recall. |
| ? | `MSG_MARK_LOCATION_RESPONSE` | ? | ? | Tell the player the result of the mark request. |
| ? | `MSG_MATCHAWARD` | ? | ? | Message to award a player with gold and/or items |
| ? | `MSG_MATCHINVITE` | ? | ? | A match is beginning and player is being invited |
| ? | `MSG_MATCHMAKERUPDATE` | ? | ? | Letting the client know that their status in the Arena MatchMaker system has changed |
| ? | `MSG_MATCHREADY` | ? | ? | Message to invite players to join a ready match zone |
| ? | `MSG_MATCHRESULT` | ? | ? | Message to award a player with gold and/or items |
| ? | `MSG_MESSAGE_PROCESS` | ? | ? | Sends a message to a process running on the server or client |
| ? | `MSG_MOVECORRECTION` | S→C | ? | The server has detected an invalid move and is correcting the client with the last valid location. |
| ? | `MSG_MOVESTATE` | ? | ? | The server is changing the movement state on a mobile |
| ? | `MSG_MUTE` | ? | ? | Message to notify the client that he has been muted |
| ? | `MSG_MUTE_RSP` | ? | ? | Message to notify the client that the mute was successful |
| ? | `MSG_NEWOBJECT` | ? | ? | Informs a client to create a brand new game object at a particular location. |
| ? | `MSG_NEWSYSSTATS` | ? | ? | The server is transmitting it's current CPU and memory usage stats. |
| ? | `MSG_NEWTICKCNT` | ? | ? | The server is transmitting the number of ticks since it was started. |
| ? | `MSG_NEWTOURNEYREWARDS` | ? | ? | Notification of tourney rewards with the data |
| ? | `MSG_NEW_MAIL` | ? | ? | Message from MailServer through ChatServer to ZoneServer |
| ? | `MSG_NOTIFYCHANNELINSTANCE` | ? | ? | Server is notifying a client about a new channel instance |
| ? | `MSG_NOTIFY_GIFT` | ? | ? | Sent by the server to notify the client they have a gift to redeem. |
| ? | `MSG_NOTMUTED` | ? | ? | Message to notify a moderator that their mute was not applied. |
| ? | `MSG_NOT_AFK` | C→S | ? | Client telling the server that something's going on |
| ? | `MSG_NPCSPEECH` | ? | ? | Output speech text from an NPC of the given name |
| ? | `MSG_OBJECT_INFO_QUERY` | ? | ? | Contains extended info about an Object |
| ? | `MSG_PARTYDISBAND` | ? | ? | The chat server is telling a client they're not in a party any more |
| ? | `MSG_PARTYJOINFAILED` | ? | ? | The chat server is notifying the client that they can't join the group |
| ? | `MSG_PARTYJOINNOTIFICATION` | ? | ? | The chat server is notifying the client what party they're in |
| ? | `MSG_PARTYLEAVE` | C→S | ? | The client wants to leave their group |
| ? | `MSG_PARTYLEAVENOTIFICATION` | ? | ? | The chat server is notifying the client that a party member left |
| ? | `MSG_PARTYLEVELUP` | ? | ? | Zone server saw someone level up |
| ? | `MSG_PARTYLEVELUPUPDATE` | ? | ? | Chat server is telling people someone leveled up |
| ? | `MSG_PARTYMULTIPLAYERMOUNTEQUIP` | ? | ? | Zone server saw someone equip a multi player mount |
| ? | `MSG_PARTYMULTIPLAYERMOUNTEQUIPUPDATE` | ? | ? | Chat server telling other people that a multi player mount is equipped |
| ? | `MSG_PARTYMULTIPLAYERMOUNTJOIN` | ? | ? | Zone server saw someone mount another player's multi-player mount |
| ? | `MSG_PARTYMULTIPLAYERMOUNTJOINUPDATE` | ? | ? | Chat server telling other people that a player joined another player's multi-player mount |
| ? | `MSG_PARTYREQUESTACCEPT` | ? | ? | The client is joining a group |
| ? | `MSG_PARTYREQUESTDECLINE` | ? | ? | The client is declining a group invite |
| ? | `MSG_PARTYREQUESTINVITE` | ? | ? | The client is trying to invite another client into a group |
| ? | `MSG_PARTYREQUESTJOIN` | ? | ? | The chat server is notifying the client someone wants them to join a group |
| ? | `MSG_PARTYREQUESTMEMBERZONES` | C→S | ? | The client asks the server for the zoneids of the members of the player's party |
| ? | `MSG_PARTYREQUESTRESPONSE` | ? | ? | The chat server is notifying the client why his invite didn't go through |
| ? | `MSG_PARTYREQUESTTIMEOUT` | ? | ? | The chat server is telling a client their invite timed out |
| ? | `MSG_PARTYSUBMITMEMBERZONES` | S→C | ? | The server sends the client the zoneids for the members of the player's party |
| ? | `MSG_PARTYUPDATE` | S→C | ? | The chat server is sending a party member's information to the client |
| ? | `MSG_PARTYZONEREQUEST` | ? | ? | A zone is asking the chat server what party a player is in |
| ? | `MSG_PARTYZONEREQUESTRESPONSE` | ? | ? | Chat server is responding to a zone server about a player's party |
| ? | `MSG_PICKUPOBJECT` | ? | ? | Informs the server to pick up an object. |
| ? | `MSG_PLACEOBJECT` | ? | ? | Place an object from inventory |
| ? | `MSG_PLAYCINEMATIC` | ? | ? | Tell the client to look up the given cinematic and play it |
| ? | `MSG_PLAYERBLACKBALLEDALERT` | ? | ? | Message to notify players that a player was muted/reported. |
| ? | `MSG_PLAYERREADYACK` | ? | ? | Asks the player to acknowledge that he is online |
| ? | `MSG_PLAYSOUND` | ? | ? | Tell the client to look up the given sound and play it |
| ? | `MSG_POSTZONEEVENTFROMCLIENT` | ? | ? | Send a ZoneEvent for the server to post for the client |
| ? | `MSG_PREVIEW_ISLAND` | ? | ? | Player wants to preview a housing island. |
| ? | `MSG_PVPUPDATEINFO` | ? | ? |  |
| ? | `MSG_QUERY_LOGOUT` | ? | ? | The client is telling the server that it's logging out |
| ? | `MSG_RADIALCHAT` | ? | ? | Server-initiated radial chat response - send to all in range of player who requested radial chat |
| ? | `MSG_RADIALQUICKCHAT` | ? | ? | Server-initiated radial quickchat response - send to all in range of player who requested radial chat |
| ? | `MSG_RADIALQUICKCHATEXT` | ? | ? | Server-initiated radial quickchat response for messages that use extended format - send to all in range of pla |
| ? | `MSG_RADIALZONECLUSTERQUICKCHAT` | ? | ? | Server-initiated radial quickchat response - send to all in range of player who requested radial chat |
| ? | `MSG_RANKING` | ? | ? | Message sent by the server in response to the MSG_GET_RANKINGS. |
| ? | `MSG_REALM_INFO_QUERY` | ? | ? | Asking/responding on realm names and populations |
| ? | `MSG_RECALL_LOCATION` | ? | ? | Tell server that player wishes to be teleported to the previously marked location. |
| ? | `MSG_RECEIVE_GIFTS` | ? | ? | Sent by the server for all gifts that the client can redeem. |
| ? | `MSG_RECEIVE_PROMOTIONS` | ? | ? | Sent by the server with a list of promotions. |
| ? | `MSG_REDEEM_GIFT` | ? | ? | Sent by the client to redeem a gift. |
| ? | `MSG_REDEEM_MAIL_GIFT` | C→S | ? | Message from client indicating they want to redeem a gift |
| ? | `MSG_REDEEM_MAIL_GIFT_RESPONSE` | C→S | ? | Message from client indicating they want to redeem a gift |
| ? | `MSG_RELEASEDELAY` | ? | ? | Message from server when Release of character is delayed |
| ? | `MSG_RELOADTEMPLATEDIR` | ? | ? | Tells client to reload template directory |
| ? | `MSG_REMOVEDSHOPPER` | ? | ? | The player is being removed as a shopper from a shopkeeper state |
| ? | `MSG_REMOVEEFFECT` | ? | ? | Remove game effect from the game object. |
| ? | `MSG_REMOVEITEMREQUEST` | ? | ? | Request to remove an item from the players inventory. |
| ? | `MSG_REMOVEOBJECT` | ? | ? | Requests removal of a instance object. |
| ? | `MSG_REMOVEPARTICLE` | ? | ? | Play a particle |
| ? | `MSG_REMOVEZONETIMER` | ? | ? | Notify client that it's unsubscribed to a zone timer. |
| ? | `MSG_REPORTADTAKEOVER` | C→S | ? | Client informing the server that an ad has attempted to navigate the main frame away |
| ? | `MSG_REQASKSERVER` | ? | ? | Send a requirement to the server to determine its output |
| ? | `MSG_REQCHATDIAGNOSTICS` | ? | ? | Asking the chat servers to tell you everything they know |
| ? | `MSG_REQUESTADVANCECHANNELINSTANCE` | ? | ? | Server response for leaving a channel |
| ? | `MSG_REQUESTCHATCODE` | ? | ? | Ask for a code to use with a friend for secure chat. |
| ? | `MSG_REQUESTCREATECHANNEL` | ? | ? | Client request to create a channel |
| ? | `MSG_REQUESTDIRECTEDCHAT` | ? | ? | Client-initiated DIRECTED chat request to a TargetID |
| ? | `MSG_REQUESTDIRECTEDCHATBYNAME` | ? | ? | Client-initiated DIRECTED chat request to a TargetName |
| ? | `MSG_REQUESTDIRECTEDQUICKCHAT` | ? | ? | Client-initiated directed quickchat request |
| ? | `MSG_REQUESTDIRECTEDQUICKCHATEXT` | ? | ? | Client-initiated directed quickchat request that uses extended format for message |
| ? | `MSG_REQUESTJOINCHANNEL` | ? | ? | Client request to join a channel |
| ? | `MSG_REQUESTJOINCHANNELBYNAME` | ? | ? | Client request to join a channel |
| ? | `MSG_REQUESTLEAVECHANNEL` | ? | ? | Client request to leave a channel |
| ? | `MSG_REQUESTLEAVECHANNELBYNAME` | ? | ? | Client request to leave a channel |
| ? | `MSG_REQUESTMAXFRIENDS` | ? | ? | Requesting max friend info from the chat server |
| ? | `MSG_REQUESTRADIALCHAT` | ? | ? | Client-initiated radial chat request |
| ? | `MSG_REQUESTRADIALFRIENDCHAT` | ? | ? | Client-initiated radial friend chat request |
| ? | `MSG_REQUESTRADIALFRIENDQUICKCHAT` | ? | ? | Client-initiated radial friend quick chat request |
| ? | `MSG_REQUESTRADIALOWNERCHAT` | ? | ? | Client-initiated radial owner chat request |
| ? | `MSG_REQUESTRADIALQUICKCHAT` | ? | ? | Client-initiated radial quickchat request |
| ? | `MSG_REQUESTRADIALQUICKCHATEXT` | ? | ? | Client-initiated radial quickchat request that uses extended format for message |
| ? | `MSG_REQUESTSESSION` | ? | ? | Client Requesting a valid jsession from the server/webserver |
| ? | `MSG_REQUESTZONECLUSTERQUICKCHAT` | ? | ? | Client-initiated radial quickchat for housing request |
| ? | `MSG_REQUEST_GIFTS` | ? | ? | Sent by the client to request a gift list. |
| ? | `MSG_REQUEST_PROMOTIONS` | ? | ? | Sent by the client to request a list of promotions. |
| ? | `MSG_RESTORECHAR_RSP` | ? | ? | Message to notify the client that the character was transfered to another account |
| ? | `MSG_RETRIEVE_MAIL` | C→S | ? | Message from client to zoneserver to get mail |
| ? | `MSG_RETRYTELEPORT` | ? | ? | Retry the previous teleport |
| ? | `MSG_SCRIPT` | ? | ? | Script Engine Message. |
| ? | `MSG_SELECT_BADGE` | ? | ? | Assign the current 'selected' badge |
| ? | `MSG_SENDCHATCODE` | ? | ? | Sending down a code generated that can be used for secure chat. |
| ? | `MSG_SENDINTERACTOPTIONS` | ? | ? | Options for dealing with an interactable object |
| ? | `MSG_SENDTEXT` | ? | ? | Message to a client that is routed through the Chat Server, but should remain unfiltered |
| ? | `MSG_SERVERMOVE` | ? | ? | A move update for a mobile, transferred from server to client (contains GID). |
| ? | `MSG_SERVERSHUTDOWN` | ? | ? | Notify the client that the zone server's shutting down. |
| ? | `MSG_SERVERTELEPORT` | ? | ? | A forced teleport message, transferred from server to client (contains GID). |
| ? | `MSG_SERVERTRANSFER` | ? | ? | Test to see if server to server transfers is possible with the current framework. |
| ? | `MSG_SERVERTUTORIALCOMMAND` | C→S | ? | Client asking the server to do something tutorial related |
| ? | `MSG_SERVER_ERROR` | ? | ? | Generic error notification from the zone server. |
| ? | `MSG_SERVER_PROCESS_RUNNING` | S→C | ? | Sent by the server to the client to associate a client process with a JobID. |
| ? | `MSG_SESSION` | ? | ? | Message sent by the server for each found session. |
| ? | `MSG_SESSION_ERROR` | ? | ? | Message sent by the server if a join session fails. |
| ? | `MSG_SESSION_PLAYER` | ? | ? | Message sent by the server for each player in a session. |
| ? | `MSG_SETHOUSECUSTOMIZATION` | ? | ? | Sets the material override for a wall or floor. |
| ? | `MSG_SPLITQUANTITY` | ? | ? | Split an into into two stacks |
| ? | `MSG_STARTSTAGEDCINEMATIC` | ? | ? | Tells the client to start a cinematic |
| ? | `MSG_START_CLIENT_PROCESS` | ? | ? | Starts a process on the client, as directed by the server. |
| ? | `MSG_START_SERVER_PROCESS` | ? | ? | Starts a process on the server, as directed by the client. |
| ? | `MSG_SUBOPTIMAL_BRACKET_RESPONSE` | ? | ? | Client answer to suboptimal bracket join request |
| ? | `MSG_TELEPORT_TO_GAME_ZONE` | ? | ? | Sent from tournament server to zone server to teleport player to MP game zone |
| ? | `MSG_TOURNAMENTUPDATE` | ? | ? | Information to forward to all zone servers |
| ? | `MSG_TRANSFERCHAR_RSP` | ? | ? | Message to notify the client that the character was transfered to another account |
| ? | `MSG_TRANSFER_INSTANCE` | ? | ? | Ask server to teleport player to different zone instance. |
| ? | `MSG_TRANSFER_REALMS` | ? | ? | Ask server to teleport player to same zone, different realm |
| ? | `MSG_TRASHINVENTORYITEM` | ? | ? | Player request to trash an inventory item, or a server telling a player to remove an inventory item |
| ? | `MSG_TUTORIALS` | ? | ? | Information about adding or removing tutorials |
| ? | `MSG_UPDATEOBJECT` | ? | ? | Updates an already-existing object. |
| ? | `MSG_UPDATEQUANTITY` | S→C | ? | Server notifies client of quantity change. |
| ? | `MSG_UPDATEZONECOUNTER` | ? | ? | Sent to client during an intra zone transfer to update zone counter |
| ? | `MSG_UPDATEZONETIMER` | S→C | ? | Notify client of a change to a zone timer. |
| ? | `MSG_USECHATCODE` | ? | ? | Ask that chat server to use a certain code to enable secure chat with a buddy. |
| ? | `MSG_VIEWACCOUNT` | ? | ? | CSR Message sent from server to show account info |
| ? | `MSG_WIZBANG` | ? | ? | Informs a client that an object has a icon above its head. |
| ? | `MSG_ZOMBIE_PLAYER` | ? | ? | The given character is link dead, and will log off in some no. of seconds |
| ? | `MSG_ZONEEVENTTIMEREXPIRED` | ? | ? | Notify the client a zone event timer has expired |
| ? | `MSG_ZONETRANSFER` | ? | ? | Transfering zones on the same server. |
| ? | `MSG_ZONETRANSFERACK` | ? | ? | The client is telling the server to go ahead and xfer. |
| ? | `MSG_ZONETRANSFERNACK` | ? | ? | The client is telling the server the xfer cannot happen. |
| ? | `MSG_ZONETRANSFERREQUEST` | ? | ? | The server is asking the client if he's ok to xfer to the specified zone |

## HotShotsMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_MG2_CONNECT` | ? | ? |  |
| ? | `MSG_MG2_MOVED` | ? | ? |  |
| ? | `MSG_MG2_REWARDS` | ? | ? |  |

## HousingMessages.xml (212 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_ADDFISHTOAQUARIUM` | C→S | ? | Client requests that the server adds fish to Aquarium |
| ? | `MSG_ADDINSTANCEFISH` | S→C | ? | Server sends one instance fish to client |
| ? | `MSG_ADDTOTREASURECARDPOSTER` | C→S | ? | Client requests that server add tc card to poster |
| ? | `MSG_AUDITATTICRESULTS` | ? | ? | From server to client, attic audit results |
| ? | `MSG_BEGINFISHINGCAST` | C→S | ? | Client tells server that they've cast a fishing spell |
| ? | `MSG_BLOCKPETSPAWN` | C→S | ? | Client requests server not spawn pet when mount is unequipped |
| ? | `MSG_BUYISLANDSPACECONFIRM` | ? | ? | Server to client |
| ? | `MSG_CASTLEGAMESREQUEST` | ? | ? | Server requests client open castle games UI |
| ? | `MSG_CASTLEGAMESREQUESTGAMEDATA` | C→S | ? | Client requests a page of games from the Castle Games NPC |
| ? | `MSG_CASTLEGAMESTELEPORTREJECTED` | S→C | ? | Server sends client rejected teleport message |
| ? | `MSG_CASTLEMAGICCANTRIP` | ? | ? | From server to client cantrip cast on object |
| ? | `MSG_CASTLEMAGICCHANGEACTION` | C→S | ? | From client to server, request action change |
| ? | `MSG_CASTLEMAGICCLEAR` | C→S | ? | From client to server to client - clear castle magic object states for non owning players |
| ? | `MSG_CASTLEMAGICCURRENTSTATE` | C→S | ? | From client to server to client - send changed object states to new player |
| ? | `MSG_CASTLEMAGICORB` | C→S | ? | Client tells server player picked up orb |
| ? | `MSG_CASTLEMAGICREQUESTALLOWMOUNTS` | C→S | ? | Client requests that server allow mounts in zone |
| ? | `MSG_CASTLEMAGICREQUESTALLOWPVP` | C→S | ? | Client requests that server allow pvp in zone |
| ? | `MSG_CASTLEMAGICREQUESTPLAYERTELEPORT` | C→S | ? | Client requests that server teleport a player in zone |
| ? | `MSG_CASTLEMAGICREQUESTPVPSTATE` | C→S | ? | Client requests that server set pvp duel modifier |
| ? | `MSG_CASTLEMAGICREQUESTRANDOM` | C→S | ? | From client to server, request a pool of random numbers |
| ? | `MSG_CASTLEMAGICREQUESTUSE` | C→S | ? | Client requests that server use item |
| ? | `MSG_CASTLEMAGICTUTORIAL` | ? | ? | Zone server starts castle magic tutorial |
| ? | `MSG_CASTLEMAGICUPDATESTATE` | ? | ? | From server to client, update castle magic state |
| ? | `MSG_CASTLETOURSADD` | C→S | ? | Client wants to add a house to castle tours |
| ? | `MSG_CASTLETOURSADDFAVORITE` | C→S | ? | From client to server, request add favorite |
| ? | `MSG_CASTLETOURSADDRESULT` | ? | ? | Server lets client know if castle was added to the tour |
| ? | `MSG_CASTLETOURSCSRRESULTS` | S→C | ? | Server sends client csr results |
| ? | `MSG_CASTLETOURSDELETECHARACTER` | S→C | ? | Chat server informs castle tours that character is being deleted |
| ? | `MSG_CASTLETOURSENABLERATINGDISPLAY` | S→C | ? | Zone server tells client to display castle tours rating UI |
| ? | `MSG_CASTLETOURSFAVORITEINFO` | S→C | ? | Housing job server tells player on zone server about a house to favorite |
| ? | `MSG_CASTLETOURSFAVORITEINFO2` | ? | ? | Housing job server filters player favorites that are still on tour to zone server |
| ? | `MSG_CASTLETOURSHALLOFFAME` | S→C | ? | Server tells client to open the hall of fame |
| ? | `MSG_CASTLETOURSHALLOFFAMERATINGS` | S→C | ? | Job Server tells zone server to about hall of fame ratings |
| ? | `MSG_CASTLETOURSHALLOFFAMERESPONSE` | S→C | ? | Server sends a hall of fame response |
| ? | `MSG_CASTLETOURSLEADERBOARDRESPONSE` | ? | ? | Client request leaderboard page and zone zerver sends it |
| ? | `MSG_CASTLETOURSPLAYERBANNED` | S→C | ? | Server tells client player is bannned |
| ? | `MSG_CASTLETOURSPOSTRATEHOUSE` | S→C | ? | Housing job server tells player on zone server to get rating activity credit |
| ? | `MSG_CASTLETOURSPREADD` | C→S | ? | Client wants to add a house to castle tours |
| ? | `MSG_CASTLETOURSRATINGDISPLAY` | S→C | ? | Zone server tells client to display castle tours rating UI |
| ? | `MSG_CASTLETOURSREMOVE` | C→S | ? | Client wants to remove a house from castle tours |
| ? | `MSG_CASTLETOURSREMOVEFAVORITE` | C→S | ? | From client to server, request remove a favorite |
| ? | `MSG_CASTLETOURSREMOVEHALLOFFAME` | S→C | ? | Job Server tells zone server to remove a hall of fame house |
| ? | `MSG_CASTLETOURSREMOVERESULT` | ? | ? | Server lets client know if castle was removed from the tour |
| ? | `MSG_CASTLETOURSREQUEST` | ? | ? | Server requests client open castle tours UI |
| ? | `MSG_CASTLETOURSREQUESTFRIENDS` | ? | ? | Player request friends houses on the tour |
| ? | `MSG_CASTLETOURSREQUESTLEADERBOARD` | ? | ? | Client request leaderboard page and zone zerver sends it |
| ? | `MSG_CASTLETOURSREQUESTMYCASTLEDATA` | C→S | ? | Client requests all of the my castles on the tour |
| ? | `MSG_CASTLETOURSREQUESTMYCASTLES` | C→S | ? | Client requests all of the my castles on the tour |
| ? | `MSG_CASTLETOURSREQUESTNEXTLEADERBOARD` | ? | ? | Client request next leaderboard house |
| ? | `MSG_CASTLETOURSSENDRATING` | C→S | ? | Client tells zone zerver a castle tours rating UI |
| ? | `MSG_CASTLETOURSTELEPORTPLAYER` | S→C | ? | Housing job server tells player on zone server to teleport to house |
| ? | `MSG_CASTLETOURSTELEPORTREJECTED` | S→C | ? | Server sends client rejected teleport message |
| ? | `MSG_CASTLETOURSVISITCASTLE` | C→S | ? | Client wants to visit a castle |
| ? | `MSG_CASTLETOURSVISITIGNORED` | ? | ? | Server requests visit ignored message |
| ? | `MSG_CATCHFISH` | C→S | ? | Client tells server about a caught fish |
| ? | `MSG_CATCHOFTHEDAYOPEN` | ? | ? | From server to client, open catch of the day window |
| ? | `MSG_CATCHSUCCESS` | S→C | ? | Server tells client if catch is successful |
| ? | `MSG_CHANGEBREADCRUMBREQUEST` | C→S | ? | From client to server requesting a bread crumb change |
| ? | `MSG_CREATETESTISLAND` | C→S | ? | Client requests that server create a test island. |
| ? | `MSG_DAILYPVPOPEN` | ? | ? | From server to client, open daily PVP window |
| ? | `MSG_DAILYQUESTCOMPLETED` | ? | ? | From server to client, open daily quest conpleted window |
| ? | `MSG_DAILYQUESTCSRDATA` | ? | ? | From server to client, send daily quest circle data |
| ? | `MSG_DAILYQUESTEXPLORE` | ? | ? | From server to client, set a daily quest explore point |
| ? | `MSG_DAILYQUESTOPEN` | ? | ? | From server to client, open daily quest window |
| ? | `MSG_DELETEEQUIPPEDHOUSINGITEM` | C→S | ? | Client requests that server delete an equipped housing item. |
| ? | `MSG_DELETEFISH` | C→S | ? | Client requests that the server deletes a fish |
| ? | `MSG_DELETEFROMATTIC` | ? | ? | Client request item be deleted from the attic. |
| ? | `MSG_DELETEMUSICLOOP` | C→S | ? | Message from client to server deleting a music loop |
| ? | `MSG_DISPLAYCATCHFISH` | S→C | ? | Server tells clients about a caught fish |
| ? | `MSG_DISPLAYCAUGHTFISH` | S→C | ? | Server tells clients about a caught fish |
| ? | `MSG_DISPOSABLEDUNGEONNOOWNER` | S→C | ? | Server informs clients that owner must be present |
| ? | `MSG_DailyPvPUpdate` | ? | ? | From server to client, update the client's cached pvp quest state |
| ? | `MSG_DailyQuestUpdate` | ? | ? | From server to client, update the client's cached quest state |
| ? | `MSG_EMPTYLOTCHECK` | C→S | ? | Client requests empty lot check. Server sends results. |
| ? | `MSG_ENDFISHINGCAST` | C→S | ? | Client tells server that they've ended a fishing spell |
| ? | `MSG_ENTERTOURNAMENTFISH` | C→S | ? | From client to server, enter a fish in the Tournament |
| ? | `MSG_ENTERTOURNAMENTFISHRESULT` | ? | ? | From server to client, position of fish in the Tournament |
| ? | `MSG_EQUIPHOUSEMUSIC` | ? | ? | Message from the client requesting music be added to a player |
| ? | `MSG_EQUIPMANNEQUINITEM` | C→S | ? | Client requests that server equip a mannequin item. |
| ? | `MSG_FISHESCAPED` | C→S | ? | Client tells server about an escaped fish |
| ? | `MSG_FISHINGCSRRESULTS` | S→C | ? | Server sends client csr results |
| ? | `MSG_FISHINGSPELLCAST` | ? | ? | Client request fishing spell cast |
| ? | `MSG_FISHTOURNAMENTLEADERBOARDOPEN` | ? | ? | From server to client, open fishing Tournament window |
| ? | `MSG_FISHTOURNAMENTLEADERBOARDREQUEST` | C→S | ? | From client to server requesting a leadboard page |
| ? | `MSG_FISHTOURNAMENTOPEN` | ? | ? | From server to client, open fishing Tournament window |
| ? | `MSG_GARDENINGCASTSPELL` | ? | ? | Message that informs other clients that gardening spell has been cast |
| ? | `MSG_GARDENINGCOMMAND` | ? | ? | Message that conveys a change in gardening state. |
| ? | `MSG_GARDENINGCOMMANDRESPONSE` | ? | ? | Message that informs client that gardening command has been handled |
| ? | `MSG_GARDENINGCSRRESULTS` | S→C | ? | Server sends client csr results |
| ? | `MSG_GARDENINGHARVESTPLANT` | C→S | ? | Client requests that server harvest a plant |
| ? | `MSG_GARDENINGHARVESTPLANTSECONDSPRING` | ? | ? | Client and server second spring harvest conformation |
| ? | `MSG_GARDENINGPELLFIZZLE` | ? | ? | Message that informs client that gardening spell fizzled |
| ? | `MSG_GARDENINGSPELLINSPECT` | ? | ? | Message that tells client to display inspect info for a plant |
| ? | `MSG_GARDENLEVELUP` | ? | ? | This player has gained a new garden level |
| ? | `MSG_HIDEHOUSINGOBJECT` | S→C | ? | Server tells client to hide or unhide housing object. |
| ? | `MSG_HOUSINGGAMEREQUESTPOWERUPLOCATIONS` | ? | ? | Message from the server to a client requesting powerup locations and message form the client to the server wit |
| ? | `MSG_HOUSINGGAMESTATUSUPDATE` | ? | ? | Message from the client to the server providing a housing game status update |
| ? | `MSG_HOUSINGGAMEUSEPOWERUP` | ? | ? | Message from the client to the server requesting to used the current powerup |
| ? | `MSG_HOUSINGOBJECTNOPICKUP` | ? | ? | From server to client, housing object can't be picked up |
| ? | `MSG_HOUSINGOBJECTPROXIMITY` | C→S | ? | Client tells the server that the player is near a housing object. |
| ? | `MSG_HOUSINGZONEPLAYER` | S→C | ? | Inform the client of players being added or removed |
| ? | `MSG_HOUSINGZONEPLAYERLIST` | S→C | ? | Inform the client of players already in housing zone |
| ? | `MSG_INTERACTIVEMUSICERROR` | S→C | ? | Server message to client of an interactive music error. |
| ? | `MSG_INTERACTIVEMUSICINUSE` | C→S | ? | Server message to client telling it than an instrument is in use. |
| ? | `MSG_INTERACTIVEMUSICINUSE2` | C→S | ? | Server message to client telling it than an instrument is in use. |
| ? | `MSG_ISLANDSPACEBUYREQUEST` | C→S | ? | Island space buy request from client to server |
| ? | `MSG_ISLANDSPACESHOPOPEN` | ? | ? | From server to client or server to client, request to open island space shop |
| ? | `MSG_MISSFISH` | C→S | ? | Client tells server about a missed fish |
| ? | `MSG_MONSTERMAGICADDMONSTER` | C→S | ? | From client to server, request add monster to a monster arena |
| ? | `MSG_MONSTERMAGICERASEMONSTER` | C→S | ? | From client to server, request erase monster to a monster arena |
| ? | `MSG_MOVEFROMATTIC` | ? | ? | Client request item be moved from the attic. |
| ? | `MSG_MOVEGEARFROMGEARVAULT` | C→S | ? | Client requests that the server move gear from a gear vault |
| ? | `MSG_MOVEGEARTOGEARVAULT` | C→S | ? | Client requests that the server move Gear to a gear vault |
| ? | `MSG_MOVEJEWELFROMJEWELVAULT` | C→S | ? | Client requests that the server move jewels from a jewel vault |
| ? | `MSG_MOVEJEWELTOJEWELVAULT` | C→S | ? | Client requests that the server move jewels to a jewel vault |
| ? | `MSG_MOVESEEDFROMGARDENINGSHED` | C→S | ? | Client requests that the server move seeds from a gardening shed |
| ? | `MSG_MOVESEEDTOGARDENINGSHED` | C→S | ? | Client requests that the server move seeds to a gardening shed |
| ? | `MSG_MOVETCFROMTCVAULT` | C→S | ? | Client requests that the server move TCs from a TC vault |
| ? | `MSG_MOVETCTOTCVAULT` | C→S | ? | Client requests that the server move TCs to a TC vault |
| ? | `MSG_MOVETOATTIC` | ? | ? | Client request item be moved to the attic. |
| ? | `MSG_NOFISHSPACE` | ? | ? | Tell the player that their fish basket is full |
| ? | `MSG_PATCHADDATTIC` | ? | ? | Tell the client to patch a blob if it can by adding an item. |
| ? | `MSG_PATCHADDHOUSINGOBJECT` | ? | ? | Tell the client to patch a blob if it can by adding an item. |
| ? | `MSG_PATCHAQUARIUM` | ? | ? | Tell the client to patch a blob if it can by changing it's aquarium info. |
| ? | `MSG_PATCHCASTLEMAGIC` | ? | ? | Tell the client to patch a blob if it can by changing it's castle magic info. |
| ? | `MSG_PATCHDELETEATTIC` | ? | ? | Tell the client to patch a blob if it can by removing an item. |
| ? | `MSG_PATCHDELETEHOUSINGOBJECT` | ? | ? | Tell the client to patch a blob if it can by deleting an item. |
| ? | `MSG_PATCHEQUIPHOUSINGOBJECT` | ? | ? | Tell the client to patch a blob if it can by changing it's equipment list. |
| ? | `MSG_PATCHGARDENING` | ? | ? | Tell the client to patch a blob for gardening. |
| ? | `MSG_PATCHHOUSE` | ? | ? | Server requests client patch new house. |
| ? | `MSG_PATCHHOUSINGBREADCRUMB` | ? | ? | Tell the client to patch a blob if it can by changing it's bread crumb info. |
| ? | `MSG_PATCHHOUSINGGARDENINGSHED` | ? | ? | Tell the client to patch a blob if it can by changing it's gardening shed info. |
| ? | `MSG_PATCHHOUSINGGEARVAULT` | ? | ? | Tell the client to patch a blob if it can by changing it's gear vault info. |
| ? | `MSG_PATCHHOUSINGJEWELVAULT` | ? | ? | Tell the client to patch a blob if it can by changing it's jewel vault info. |
| ? | `MSG_PATCHHOUSINGMUSICOBJECT` | ? | ? | Tell the client to patch a blob if it can by changing it's music player info. |
| ? | `MSG_PATCHHOUSINGSIGNOBJECT` | ? | ? | Tell the client to patch a blob if it can by changing it's sign info. |
| ? | `MSG_PATCHHOUSINGTELEPORTEROBJECT` | ? | ? | Tell the client to patch a blob if it can by changing it's teleporter info. |
| ? | `MSG_PATCHHOUSINGTRAIN` | ? | ? | Tell the client to patch a blob if it can by changing it's train info. |
| ? | `MSG_PATCHMONSTERARENA` | ? | ? | Tell the client to patch a blob if it can by changing it's monster arena info. |
| ? | `MSG_PATCHMUSICLOOP` | ? | ? | Tell the client to patch a blob if it can by changing music loops |
| ? | `MSG_PATCHREMOVETEXTUREREMAP` | ? | ? | Tell the client to patch a blob if it can by removing a texture from the remap list. |
| ? | `MSG_PATCHTEXTUREREMAP` | ? | ? | Tell the client to patch a blob if it can by changing a texture remap list. |
| ? | `MSG_PATCHTINTHOUSINGOBJECT` | ? | ? | Tell the client to patch a blob if it can by tinting an item. |
| ? | `MSG_PATCHTREASURECARDPOSTER` | ? | ? | Tell the client to patch a blob if it can by changing it's tc poster info. |
| ? | `MSG_PATCHTREASURECARDVAULT` | ? | ? | Tell the client to patch a blob if it can by changing it's tc vault info. |
| ? | `MSG_PATCHUPDATEHOUSINGOBJECT` | ? | ? | Tell the client to patch a blob if it can by updating an item. |
| ? | `MSG_PATCHUPEXTENDEDTILE` | ? | ? | Tell the client to patch a blob if it can by setting the extended tile data. |
| ? | `MSG_PETTOMESCANATTIC` | ? | ? | Client request that the server scan the attic for pets to add to the pet tome. |
| ? | `MSG_PICKUPALL` | C→S | ? | Client requests that server pick up all objects on lot. |
| ? | `MSG_PICKUPHOUSINGTEXTURE` | C→S | ? | Client sends server housing texture to pick up |
| ? | `MSG_PLACEHOUSINGFISH` | ? | ? | Tell the server that player wishes to place a fish. |
| ? | `MSG_PLACEHOUSINGOBJECT` | ? | ? | Tell the server that player wishes to place an object. |
| ? | `MSG_PLAYERTELEPORTINGTOFRIEND` | S→C | ? | Chat server tells housing job server when a player teleports to a friend |
| ? | `MSG_PLAYINTERACTIVEMUSIC` | ? | ? | Message to play an instrument sample |
| ? | `MSG_PLAYINTERACTIVEMUSIC2` | ? | ? | Message to play an instrument sample |
| ? | `MSG_PLAYINTERACTIVEMUSICLOOP` | ? | ? | Message to play a loop |
| ? | `MSG_PLAYINTERACTIVEMUSICLOOPING` | ? | ? | Message to play an instrument sample |
| ? | `MSG_PLAYINTERACTIVEMUSICLOOPING2` | ? | ? | Message to play an instrument sample |
| ? | `MSG_PLAYTRAINSOUND` | ? | ? | Play a train sound. |
| ? | `MSG_REMOVEFISHFROMAQUARIUM` | C→S | ? | Client requests that the server from fish from Aquarium |
| ? | `MSG_REMOVEHOUSEMUSIC` | ? | ? | Message from the client removing music from a player |
| ? | `MSG_REPORTHOUSE` | C→S | ? | Client sends server info about a house report. |
| ? | `MSG_REQUESTALLFISH` | C→S | ? | Client requests a players fish and server sends them |
| ? | `MSG_REQUESTATTIC` | C→S | ? | Client sends message to the server requesting attic data. |
| ? | `MSG_REQUESTCATCHSUCCESS` | C→S | ? | Client requests catch success |
| ? | `MSG_REQUESTDEEDZONE` | ? | ? | Server requests client load a zone for a deed |
| ? | `MSG_REQUESTFISHHISTORY` | C→S | ? | Client requests a players fish history and server sends them |
| ? | `MSG_REQUESTHOUSEOWNERCHARACTERID` | C→S | ? | Client requests owner character id and server send it. |
| ? | `MSG_REQUESTHOUSETRANSFERLIST` | C→S | ? | Client requests a list of houses that are ok to transfer to the shared bank |
| ? | `MSG_REQUESTHOUSINGZONE` | ? | ? | Server requests client load a zone for a TeleportProximityBehavior |
| ? | `MSG_REQUESTHOUSINGZONETELEPORT` | ? | ? | Server requests client load a zone for a ResTeleport |
| ? | `MSG_REQUESTINTERACTIVEMUSIC` | ? | ? | Message from the server for client to open instrument UI |
| ? | `MSG_REQUESTISLANDSWITCH` | ? | ? | Message and ack checks if island is active. |
| ? | `MSG_REQUESTRESTORESTATE` | C→S | ? | Client requests an object state restore |
| ? | `MSG_REQUESTSENDAWAY` | ? | ? | Send from lot owner to player they want to go away. |
| ? | `MSG_REQUESTTELEPORTERHOUSINGCONFIRM` | ? | ? | Server requests client confrim a teleport for a HousingTeleporterBehavior |
| ? | `MSG_REQUESTTELEPORTERHOUSINGZONE` | ? | ? | Server requests client load a zone for a HousingTeleporterBehavior |
| ? | `MSG_REQUESTTRANSITION` | ? | ? | Server requests client start the zone transition |
| ? | `MSG_REQUEST_BLOBS` | ? | ? | Server and client message to request blobs. |
| ? | `MSG_RESPEC` | ? | ? | Server to client opens Respec Hud |
| ? | `MSG_SELECTHOUSEMUSIC` | ? | ? | Message from the client selecting music from a player |
| ? | `MSG_SELECTMUSICSTYLE` | ? | ? | Message from the client selecting music style for a player |
| ? | `MSG_SELLFISHOPEN` | ? | ? | From server to client, open sell fish window |
| ? | `MSG_SELLFISHREQUEST` | C→S | ? | Client requests to sell some fishies |
| ? | `MSG_SENDHOUSINGOBJECTSTATES` | S→C | ? | Message from the server to the client with changes in housing object states |
| ? | `MSG_SENDHOUSINGTEXTUREINFO` | C→S | ? | Client sends server housing texture choice |
| ? | `MSG_SEND_BLOB` | S→C | ? | Server sends the client a blob. |
| ? | `MSG_SETATTICID` | S→C | ? | Server sends a new attic gid to the client. |
| ? | `MSG_SETFISHINGPLAYERS` | S→C | ? | Server sends fishing players to client |
| ? | `MSG_SETHOUSESIGN` | ? | ? | Client request to server to set house sign text |
| ? | `MSG_SETHOUSETELEPORTER` | ? | ? | Client request to server to set house teleport position |
| ? | `MSG_SETHOUSINGGAMESTATE` | S→C | ? | Message from the server to the client to set the state of a housing game |
| ? | `MSG_SETHOUSINGPALETTE` | ? | ? | Sets the palette indices for a housing object |
| ? | `MSG_SETINSTANCEFISH` | S→C | ? | Server sends instance fish to client |
| ? | `MSG_SETINVISIBLETOFRIENDS` | ? | ? | Client request to server to set invisible to friends flag |
| ? | `MSG_SETMUSICLOOP` | C→S | ? | Message from client to server setting a music loop |
| ? | `MSG_SETNEXTTRAIN` | ? | ? | Set the next train. |
| ? | `MSG_SETTILEWALLPAPER` | C→S | ? | Client requests that the server set the tile or wallpaper for an object |
| ? | `MSG_SHOWFISHINGCAST` | S→C | ? | Server tells client to play fishing cast |
| ? | `MSG_STARTHOUSINGGAME` | S→C | ? | Message from the server to the client to start a housing game |
| ? | `MSG_STARTTRAIN` | ? | ? | Start a train. |
| ? | `MSG_STOPINTERACTIVEMUSICLOOP` | ? | ? | Message to stop a loop |
| ? | `MSG_SWITCHGOTOCOMMONS` | S→C | ? | Server tells client to switch the goto commons button |
| ? | `MSG_TELEPORTEDTODELETEDLOT` | ? | ? | Send from server to explain why player was teleported to fallback |
| ? | `MSG_TELEPORTTOSTART` | ? | ? | Client request player teleport to start of house |
| ? | `MSG_UPDATEATTICCOUNT` | ? | ? | Server updates clients attic item count. |
| ? | `MSG_UPDATEGARDENINGXP` | ? | ? | The player has changed gardening xp or gardening level |
| ? | `MSG_UPDATEHOUSINGOBJECT` | ? | ? | Tell the server that player wishes to update an object. |
| ? | `MSG_UPDATEHOUSINGPET` | ? | ? | Update the movement of a housing pet. |
| ? | `MSG_UPDATEISLANDSPACE` | S→C | ? | New info about island space sent to the client |
| ? | `MSG_UPDATEMAXIMUMHOUSINGITEMS` | ? | ? | Message from the server acknowledging a housing item increase |
| ? | `MSG_UPDATETRAIN` | ? | ? | Update the movement of a train. |

## LoginMessages.xml (30 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| 1 | `MSG_CHARACTERINFO` | ? | ? | Character Info |
| 10 | `MSG_SELECTCHARACTER` | ? | ? | Select Character. |
| 11 | `MSG_SERVERLIST` | ? | ? | Server List. |
| 12 | `MSG_STARTCHARACTERLIST` | ? | ? | Start Sending the Character List |
| 13 | `MSG_USER_AUTHEN` | ? | 1 | User Authentication Request Message. |
| 14 | `MSG_USER_AUTHEN_RSP` | ? | 1 | User Authentication Response Message. |
| 15 | `MSG_USER_VALIDATE` | ? | 1 | User Validation Request Message. |
| 16 | `MSG_USER_VALIDATE_RSP` | ? | 1 | User Validation Response Message. |
| 17 | `MSG_DISCONNECT_LOGIN_AFK` | ? | ? | Telling the client that its being disconnected. |
| 18 | `MSG_LOGIN_NOT_AFK` | C→S | ? | Client telling the server that something's going on |
| 19 | `MSG_LOGINSERVERSHUTDOWN` | ? | ? | Notify the client that the Login server's shutting down. |
| 2 | `MSG_CHARACTERLIST` | ? | ? | Finished Sending the Character List. |
| 20 | `MSG_USER_ADMIT_IND` | ? | ? | Indicates whether the user is permitted to enter the game. |
| 21 | `MSG_WEBCHARACTERINFO` | ? | ? | Web Character Info |
| 22 | `MSG_USER_AUTHEN_V2` | ? | 1 | User Authentication Request Message. |
| 23 | `MSG_SAVECHARACTER` | ? | ? | Save Character. |
| 24 | `MSG_WEB_AUTHEN` | ? | 1 | User Authentication From Web Request Message. |
| 25 | `MSG_WEB_VALIDATE` | ? | 1 | User Validation Request Message From Web. |
| 26 | `MSG_CHANGECHARACTERNAME` | ? | ? | Request to change a character name from the client. |
| 27 | `MSG_USER_AUTHEN_V3` | ? | 1 | User Authentication Request Message. |
| 28 | `MSG_LOGINLOGCHARACTERCREATION` | C→S | ? | Client requests login server log character creation progress |
| 29 | `MSG_FULFILLPROMOCODE` | C→S | ? | Fulfill promo code from client and response |
| 3 | `MSG_CHARACTERSELECTED` | ? | ? | Character successfully selected. |
| 30 | `MSG_REQUESTNAMELOCALELOGIN` | C→S | ? | Client requests name locale settings from the server |
| 4 | `MSG_CREATECHARACTER` | C→S | ? | Client sends this to try to create a new character. |
| 5 | `MSG_CREATECHARACTERRESPONSE` | S→C | ? | Server sends this when character creation is completed. |
| 6 | `MSG_DELETECHARACTER` | C→S | ? | Client has requested a character to be deleted permanently. |
| 7 | `MSG_DELETECHARACTERRESPONSE` | S→C | ? | Server has confirmed/denied a deletion. |
| 8 | `MSG_REQUESTCHARACTERLIST` | ? | ? | Request Character List. |
| 9 | `MSG_REQUESTSERVERLIST` | ? | ? | Request Server List. |

## MoveBehaviorMessages.xml (4 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_MB_MOVE` | C→S | ? | A move update for a mobile, transferred from client to server. |
| ? | `MSG_MB_MOVESTATE` | ? | ? | The server is changing the movement state on a mobile |
| ? | `MSG_MB_MOVE_T` | C→S | ? | A move update for a mobile, transferred from client to server. |
| ? | `MSG_MB_TELEPORT` | ? | ? | A forced teleport message, transferred from server to client (contains GID). |

## PatchMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| 1 | `MSG_LATEST_FILE_LIST` | C→S | 0 | Patch Client sends this message to request the latest file list.  Patch Server sends this message to tell the  |
| 2 | `MSG_LATEST_FILE_LIST_V2` | C→S | 0 | Patch Client sends this message to request the latest file list.  Patch Server sends this message to tell the  |
| 3 | `MSG_NEXT_VERSION` | C→S | 0 | Patch Client sends this message with the current version of a specific package.  Patch Server replies with the |

## PetMessages.xml (55 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_CHEERCOSTMAPUPDATE` | ? | ? | Sent from server to client fixup the cheercostmods |
| ? | `MSG_DERBYEFFECTAPPLY` | ? | ? | Sent from server to client to apply a derby effect. |
| ? | `MSG_DERBYEFFECTREMOVE` | ? | ? | Sent from server to client to remove a derby effect. |
| ? | `MSG_DERBYEFFECTSLISTUPDATE` | ? | ? | Sent from server to client represent the remaining active effects. |
| ? | `MSG_DERBYLOCATION` | ? | ? | Sent from server to client to update a racers location. |
| ? | `MSG_DERBYPETENERGYINFO` | ? | ? | Sent from server to client to set pet energy info |
| ? | `MSG_DERBYSTATMOD` | ? | ? | Sent from server to client to modify a pet stat. |
| ? | `MSG_DERBYSYNC` | ? | ? | Sent from server to client to sync derby locations |
| ? | `MSG_HATCHEGGNOW` | C→S | ? | Client requests that an egg is hatched for gold |
| ? | `MSG_LENTPET` | ? | ? | Server lets client know they lent their pet |
| ? | `MSG_PETDERBYBUFF` | ? | ? | Message to notify buffs |
| ? | `MSG_PETDERBYCHEER` | ? | ? | Message to cheer |
| ? | `MSG_PETDERBYJUMPDUCK` | ? | ? | Message to Jump or Duck |
| ? | `MSG_PETDERBYLAP` | ? | ? | Message to notify lap change |
| ? | `MSG_PETDERBYMODIFYSTAT` | ? | ? | Message to modify stats |
| ? | `MSG_PETDERBYMORALE` | ? | ? | Message to adjust Morale |
| ? | `MSG_PETDERBYPHOTOFINISH` | ? | ? | Message to notify race finish |
| ? | `MSG_PETDERBYPLAYERLEFT` | ? | ? | Message to notify a player left |
| ? | `MSG_PETDERBYSLOW` | ? | ? | Message to slow |
| ? | `MSG_PETDERBYSPEED` | ? | ? | Message to adjust Speed |
| ? | `MSG_PETDERBYSTART` | ? | ? | Message to notify race start steps |
| ? | `MSG_PETDERBYSWITCHLANE` | ? | ? | Message to switch lanes |
| ? | `MSG_PETDERBYSWITCHLANEFAIL` | ? | ? | Message that the attempt to switch lanes failed |
| ? | `MSG_PETDERBYUSETALENT` | ? | ? | Message to Use a Talent |
| ? | `MSG_PETEGGMORPHED` | ? | ? | Tell a client that an egg was created |
| ? | `MSG_PETENERGYMAX` | ? | ? | Tell client his new max energy |
| ? | `MSG_PETENERGYTICK` | ? | ? | Tell client our pet regained a point of energy |
| ? | `MSG_PETGAMEDANCE` | ? | ? | Sent from server to client to control the game. |
| ? | `MSG_PETGAMEDATA` | ? | ? | Sent from server to client to set up a round |
| ? | `MSG_PETGAMEDERBYRESULTS` | ? | ? | Sent from server to client with derby results |
| ? | `MSG_PETGAMEDROPBONUS` | ? | ? | Sent from server to client to control the game. |
| ? | `MSG_PETGAMEDROPOBJECT` | ? | ? | Sent from server to client to control the game. |
| ? | `MSG_PETGAMEEND` | ? | ? | Sent from server to client to end a pet game |
| ? | `MSG_PETGAMEENDING` | ? | ? | Sent from server to client to end a pet game |
| ? | `MSG_PETGAMEINDIVIDUALRESULTS` | C→S | ? | Sent from server to client send down individual-specific data |
| ? | `MSG_PETGAMEINIT` | ? | ? | Sent from server to client to initialize the game |
| ? | `MSG_PETGAMEJOIN` | C→S | ? | Sent from client to server to initiate a pet game |
| ? | `MSG_PETGAMEJOINRSP` | ? | ? | Sent from server to cientl for ack that they can acutally join a pet game |
| ? | `MSG_PETGAMEJUMP` | ? | ? | Jump message for Gobbler Drop, etc. |
| ? | `MSG_PETGAMEMAZE` | ? | ? | Sent from server to client to control the game. |
| ? | `MSG_PETGAMEREADY` | C→S | ? | Sent from client to server to say the player is ready |
| ? | `MSG_PETGAMESNACKFEEDFAILED` | ? | ? | Sent from server to client as snack feeding failure. |
| ? | `MSG_PETGAMESNACKFEEDSUCCESS` | ? | ? | Sent from server to client as snack feeding success. |
| ? | `MSG_PETGAMESTART` | ? | ? | Sent from server to client to start a pet game |
| ? | `MSG_PETHATCHED` | ? | ? | Tell a client that a pet hatched |
| ? | `MSG_PETLEVELUP` | ? | ? | Tell client our pet just went up a level |
| ? | `MSG_PETMORPHCANAFFORD` | ? | ? | Tell a client that they can or cant afford to morph |
| ? | `MSG_PETMORPHINGSLOT` | ? | ? | Tell the client a change occured with a morphing slot |
| ? | `MSG_PETMORPHREADY` | ? | ? | Tell a client that another partner has changed its readiness |
| ? | `MSG_PETMORPHSET` | ? | ? | Tell a client that another partner has chosen a different pet for morphing |
| ? | `MSG_PETSNACKADD` | S→C | ? | Notifying the client of a brand new petsnack |
| ? | `MSG_PETSNACKREMOVE` | ? | ? | Notifying the client to drop a petsnack |
| ? | `MSG_PETSNACKREMOVEREQUEST` | ? | ? | Notify the server to remove a petsnack |
| ? | `MSG_PETSNACKUPDATE` | ? | ? | The quantity of a petsnack stack has changed |
| ? | `MSG_PETUPDATEBEHAVIOR` | ? | ? | Tell a client the new state of the behavior after a major update |

## PhysicsBehaviorMessages.xml (6 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_PHYSICS_FORCE` | ? | ? | PhysicsBehavior message. |
| ? | `MSG_PHYSICS_FORCE_AT_POS` | ? | ? | PhysicsBehavior message. |
| ? | `MSG_PHYSICS_GRAB` | ? | ? | PhysicsBehavior message. |
| ? | `MSG_PHYSICS_RELEASE` | ? | ? | PhysicsBehavior message. |
| ? | `MSG_PHYSICS_STATE` | ? | ? | PhysicsBehavior message. |
| ? | `MSG_PHYSICS_TORQUE` | ? | ? | PhysicsBehavior message. |

## PotionMotionMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_MG5_CONNECT` | ? | ? |  |
| ? | `MSG_MG5_MOVED` | ? | ? |  |
| ? | `MSG_MG5_REWARDS` | ? | ? |  |

## QuestMessages.xml (19 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_ACCEPTQUEST` | ? | ? | Tell the server we want to accept an offered quest |
| ? | `MSG_CANACQUIREWORLDELIXIR` | S→C | ? | Notification to the client if a world elixir can be bought |
| ? | `MSG_COMPLETEGOAL` | ? | ? | The given goal has just become complete |
| ? | `MSG_COMPLETEPERSONA` | ? | ? | Tell the server to complete talking to an NPC |
| ? | `MSG_COMPLETEQUEST` | S→C | ? | Notification to the client that a quest has been completed |
| ? | `MSG_DEBUGQUESTDATA` | S→C | ? | Informing the client of a set of things an NPC can do |
| ? | `MSG_DECLINEQUEST` | ? | ? | Tell the server about a declined quest |
| ? | `MSG_GETNEXTWORLD` | S→C | ? | Send to the client the next world to be completed |
| ? | `MSG_INTERACTNPC` | ? | ? | Some kind of interaction with an NPC |
| ? | `MSG_NPCINFO` | ? | ? | Send basic header information on an NPC |
| ? | `MSG_PERSONAINFO` | ? | ? | Option to complete a persona goal, sent to client |
| ? | `MSG_QUESTOFFER` | ? | ? | Info block for a quest being offered by an NPC |
| ? | `MSG_QUESTREADYTOTURNIN` | S→C | ? | Notification to the client that a quest is ready to turn in |
| ? | `MSG_REMOVEGOAL` | ? | ? | Tell the client to dump the goal |
| ? | `MSG_REMOVEQUEST` | ? | ? | Tell the client to dump the quest |
| ? | `MSG_SENDGOAL` | ? | ? | Info for a given goal |
| ? | `MSG_SENDNPCOPTIONS` | S→C | ? | Informing the client of a set of things an NPC can do |
| ? | `MSG_SENDQUEST` | ? | ? | Info for a given quest |
| ? | `MSG_UPDATEUSERHIDDENQUESTS` | C→S | ? | Update the user hidden quests list from client to server |

## ScriptDebuggerMessages.xml (20 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_ADD_BREAKPOINT` | ? | ? | Client is adding a breakpoint. |
| ? | `MSG_ADD_MESSAGE` | S→C | ? | Server sends any this message for any debug messages. |
| ? | `MSG_ADD_PROCESS` | S→C | ? | Server sends this message to signify a new process. |
| ? | `MSG_ADD_WATCH` | ? | ? | Client is adding a watch. |
| ? | `MSG_ATTACH_PROCESS` | ? | ? | Client request to attach to script PID for debugging. |
| ? | `MSG_BREAK_PROCESS` | ? | ? | Client is requesting to break a process. |
| ? | `MSG_DEL_BREAKPOINT` | ? | ? | Client is removing a breakpoint. |
| ? | `MSG_DEL_WATCH` | ? | ? | Client is removing a watch. |
| ? | `MSG_DETACH_PROCESS` | ? | ? | Client is detaching from script process. |
| ? | `MSG_ENUM_PROCESS` | C→S | ? | Client sends this message to request a process list from the server. |
| ? | `MSG_KILL_PROCESS` | ? | ? | Client is requesting the specified process be killed. |
| ? | `MSG_PROCESS_STATE` | S→C | ? | Server sends this message to the client with the XML debug state. |
| ? | `MSG_PROCESS_STATUS` | S→C | ? | Server sends this message to the client with the process status. |
| ? | `MSG_REMOVE_PROCESS` | S→C | ? | Server sends this message to signify a closed process. |
| ? | `MSG_RUN_PROCESS` | ? | ? | Client is requesting to run a process. |
| ? | `MSG_SEND_STATE` | ? | ? | Client requesting the current process state. |
| ? | `MSG_SET_VARIABLE` | ? | ? | Client is setting a variable. |
| ? | `MSG_START_PROCESS` | ? | ? | Client is starting a script process. |
| ? | `MSG_STEPOVER_PROCESS` | ? | ? | Client is requesting to stepover a process. |
| ? | `MSG_STEP_PROCESS` | ? | ? | Client is requesting to step a process. |

## ShockALockMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_MG3_CONNECT` | ? | ? |  |
| ? | `MSG_MG3_MOVED` | ? | ? |  |
| ? | `MSG_MG3_REWARDS` | ? | ? |  |

## SkullRidersMessages.xml (3 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_SKULLRIDERS_CONNECT` | ? | ? |  |
| ? | `MSG_SKULLRIDERS_MOVED` | ? | ? |  |
| ? | `MSG_SKULLRIDERS_REWARDS` | ? | ? |  |

## SoblocksMessages.xml (23 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_SOBLOCKS_ADVANCEOFF` | ? | ? |  |
| ? | `MSG_SOBLOCKS_ADVANCEON` | ? | ? |  |
| ? | `MSG_SOBLOCKS_ATTACK` | ? | ? |  |
| ? | `MSG_SOBLOCKS_COUNTDOWN` | ? | ? |  |
| ? | `MSG_SOBLOCKS_ENDGAME` | ? | ? |  |
| ? | `MSG_SOBLOCKS_FREEZEBLOCKS` | ? | ? |  |
| ? | `MSG_SOBLOCKS_INFO` | ? | ? |  |
| ? | `MSG_SOBLOCKS_LEVELUP` | ? | ? |  |
| ? | `MSG_SOBLOCKS_LOSS` | ? | ? |  |
| ? | `MSG_SOBLOCKS_PAUSE` | ? | ? |  |
| ? | `MSG_SOBLOCKS_PAUSEOFF` | ? | ? |  |
| ? | `MSG_SOBLOCKS_PAUSEON` | ? | ? |  |
| ? | `MSG_SOBLOCKS_READY` | ? | ? |  |
| ? | `MSG_SOBLOCKS_REQUESTROW` | ? | ? |  |
| ? | `MSG_SOBLOCKS_RESETGAME` | ? | ? |  |
| ? | `MSG_SOBLOCKS_ROCKDROP` | ? | ? |  |
| ? | `MSG_SOBLOCKS_ROWINFO` | ? | ? |  |
| ? | `MSG_SOBLOCKS_SELECTGAME` | ? | ? |  |
| ? | `MSG_SOBLOCKS_SENDROW` | ? | ? |  |
| ? | `MSG_SOBLOCKS_SETLEVEL` | ? | ? |  |
| ? | `MSG_SOBLOCKS_STARTSWAP` | ? | ? |  |
| ? | `MSG_SOBLOCKS_TIMEDDROP` | ? | ? |  |
| ? | `MSG_SOBLOCKS_WIN` | ? | ? |  |

## TestManagerMessages.xml (2 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| 100 | `MSG_LOGIN` | ? | ? | Login Message. |
| 101 | `MSG_LOGINRESPONSE` | ? | ? | Login Response Message. |

## WizCombatMessages.xml (36 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_ALLOWLEAVEPVP` | ? | ? | Informing a client to allow a player to leave a duel before it's destroyed. |
| ? | `MSG_COMBATACTIONS` | S→C | ? | The server informing a client of all the actions that have taken place this round. |
| ? | `MSG_COMBATADD` | S→C | ? | The server informing a client that a new participant has joined the fray. |
| ? | `MSG_COMBATAFK` | S→C | ? | The server informing a client of the player's combat afk status.  The client requesting that the server remove |
| ? | `MSG_COMBATCHEAT` | C→S | ? | The client asking the server for its participant to be invincible. |
| ? | `MSG_COMBATDRAW` | ? | ? | A client is requesting a card to be drawn from his sideboard. (Treasure Card Vault) |
| ? | `MSG_COMBATFLEE` | S→C | ? | The server informing the participants that someone has fled. |
| ? | `MSG_COMBATHAND` | S→C | ? | The server informing a client of the cards in his hand, the number remaining in the deck, and the total number |
| ? | `MSG_COMBATHEALTH` | S→C | ? | The server informing a client the health each combat participant has in a particular duel. |
| ? | `MSG_COMBATLOADED` | ? | ? | This message forces a duel to refresh its view |
| ? | `MSG_COMBATMATCHRESULT` | S→C | ? | The server informing the client who won the match. |
| ? | `MSG_COMBATMOVE` | ? | ? | The client selecting a move of combat.  MoveType can be 0 for pass, 1 for attack, 2 for cast on a spell, 3 for |
| ? | `MSG_COMBATMOVESELECTION` | S→C | ? | The server informing a client about a teammate's move selection in planning phase. |
| ? | `MSG_COMBATPAUSED` | S→C | ? | This is sent from the server to the clients to tell them to pause or unpause combat |
| ? | `MSG_COMBATPHASE` | ? | ? | The server telling clients the phase of combat has changed. |
| ? | `MSG_COMBATPHASEFORSPECTATORS` | ? | ? | The server telling clients the phase of combat has changed. |
| ? | `MSG_COMBATPIPS` | S→C | ? | The server informing a client the number of pips/powerpips each combat participant has in a particular duel. |
| ? | `MSG_COMBATREMOVE` | S→C | ? | The server informing a client that a participant has fled the battle. |
| ? | `MSG_COMBATREVEALHANGING` | S→C | ? | The server informing clients that a cloaked hanging effect has been revealed. |
| ? | `MSG_COMBATSTATS` | S→C | ? | The server informing a client the stats each combat participant has in a particular duel. |
| ? | `MSG_COMBATUPFIRST` | ? | ? | Notifies nearby players who is up first in a duel. |
| ? | `MSG_COMBATVICTORY` | C→S | ? | The client informing the server that it is done with a match. |
| ? | `MSG_DISMISS_SUMMON` | ? | ? | Client requesting the server to dismiss a minion or henchmen from the combat |
| ? | `MSG_DUEL` | S→C | ? | Informing a client of the contents of a Duel via Serialization. |
| ? | `MSG_ENDDUEL` | ? | ? | Informing a client to destroy and remove a Duel. |
| ? | `MSG_PETWILLCAST` | ? | ? | Client request pet will cast |
| ? | `MSG_SETDUELTIMER` | ? | ? | Set the players available time (in seconds) for the duel |
| ? | `MSG_SETPLANNINGPHASETIMER` | S→C | ? | The server informing a client the current planning phase timer setting. |
| ? | `MSG_SETST` | S→C | ? | The server sending updated Stat Rebalance Settings to a client . |
| ? | `MSG_SETST2` | S→C | ? | The server sending updated Stat Rebalance Settings to a client . |
| ? | `MSG_SETSTATUS` | ? | ? | Set the players Time left status |
| ? | `MSG_SHOWCOMBATUI` | S→C | ? | The server informing a client to show the combat UI for a particular duel. |
| ? | `MSG_SHOWPETCARD` | S→C | ? | Server tells client to show pet card |
| ? | `MSG_SIGILSPELL` | S→C | ? | Server notifying the client of a queued up sigil spell |
| ? | `MSG_UPDATECOMBATPARTICIPANT` | ? | ? | Server update combat participant information |
| ? | `MSG_UPDATEDUELTIMER` | ? | ? | Send the remaining time (in seconds) for the duel |

## WizardMessages.xml (253 messages)

| Order/Type | Message | Dir | AccessLvl | Description |
|---|---|---|---|---|
| ? | `MSG_ACCEPTQUESTBOGUS` | ? | ? | Accept a quest that was only offered through a CSR message, or increment its progress |
| ? | `MSG_ACCESSPASSBUYCONFIRM` | S→C | ? | Server tells client whether success or not |
| ? | `MSG_ACCESSPASSBUYREQUEST` | C→S | ? | Client tells server which access pass this client wants to buy |
| ? | `MSG_ACCESSPASSDECLINED` | ? | ? | Check if a temporary quest should be added. |
| ? | `MSG_ACCESSPASSINFOREQUEST` | C→S | ? | Client asks server to send offer for this pass |
| ? | `MSG_ACCESSPASSOFFER` | ? | ? | Server gives client zone names and cost of access pass |
| ? | `MSG_ACCESSPASSREJECTED` | S→C | ? | Server tells client which access pass it was just rejected from |
| ? | `MSG_ACTORDIALOG` | ? | ? | Information about NPC conversation |
| ? | `MSG_ADDQUESTFINDER` | ? | ? | Tell the client to add quest finder "quest" |
| ? | `MSG_ADDSPELLTOBOOK` | ? | ? | Update the user's spellbook by adding a spell to it |
| ? | `MSG_ADDSPELLTODECK` | ? | ? | Update the user's deck by adding a spell to it |
| ? | `MSG_ADDTREASURESPELLTOBOOK` | ? | ? | Update the user's treasure book by adding a spell to it |
| ? | `MSG_ADDTREASURESPELLTODECK` | ? | ? | Update the user's deck by adding a treasure card to it |
| ? | `MSG_ADVENTUREPARTYMESSAGE` | S→C | ? | Server sends client an adventure party message |
| ? | `MSG_AGGRO` | S→C | ? | Server informing clients that an object is being aggroed to a sigil. |
| ? | `MSG_ALCHEMYSTATION` | ? | ? | Tell the client to open the workbench window |
| ? | `MSG_ARENA_ERROR` | ? | ? | Sent from server with a description of what happened |
| ? | `MSG_AUCTIONHOUSECONTENTS` | ? | ? | Server to Client with AH contents to display |
| ? | `MSG_AUCTIONHOUSEMOREACKNOWLEDGEMENT` | ? | ? | Server to Client with buy or sell more acknowledgement info |
| ? | `MSG_AUCTIONHOUSEREQUEST` | ? | ? | Client request to buy, sell, or unsub |
| ? | `MSG_AUCTIONREQUESTBANK` | C→S | ? | Client requests bank for the auction house. |
| ? | `MSG_AUCTIONRESPONSE` | ? | ? | Server to Client with AH response to various commands |
| ? | `MSG_BANKDELETE` | C→S | ? | Client tells server to permanently delete |
| ? | `MSG_BANKDELETECONFIRM` | S→C | ? | Server sends confirm to client |
| ? | `MSG_BANKTOBANKCONFIRM` | S→C | ? | Server tells client confirmed transfer between bank and shared bank or vice versa |
| ? | `MSG_BANKTOINVCONFIRM` | S→C | ? | Server tells client confirmed |
| ? | `MSG_BOOSTERDISTRIBUTIONRESULTS` | ? | ? | Test booster pack distribution results |
| ? | `MSG_BRACKETREPORT` | ? | ? | Bracket report |
| ? | `MSG_BUYENERGYCONFIRM` | ? | ? | Server to client |
| ? | `MSG_CHATFILTERBLACK` | S→C | ? | Server tells client to add banned phrase (or word?) to blacklist |
| ? | `MSG_CHATFILTERWHITE` | S→C | ? | Server tells client to add allowable word (or phrase?) to whitelist |
| ? | `MSG_CHOOSEFOCUS` | ? | ? | Ask to choose focus in given school |
| ? | `MSG_CLEARALLCRAFTINGSLOTS` | S→C | ? | Server tells client to clear all crafting slots. |
| ? | `MSG_CLEAR_EQUIPPED_DECK` | S→C | ? | Send a message to the client to request the equipped deck be purged of spells |
| ? | `MSG_COMPLETEDIALOG` | ? | ? | Sent to server indicating dialog is complete |
| ? | `MSG_CONTROLMUSIC` | ? | ? | Tell the client to Stop/Restart background music |
| ? | `MSG_CRAFTINGSLOTADD` | S→C | ? | Notifying the client of a new crafting slot |
| ? | `MSG_CRAFTINGSLOTCOUNT` | ? | ? | Tell the client how many bonus slots there are |
| ? | `MSG_CRAFTINGSLOTREMOVE` | ? | ? | Notifying the client that a crafting slot has expired |
| ? | `MSG_CREATEBOOSTERDISTRIBUTION` | ? | ? | Test booster pack distribution |
| ? | `MSG_CROWNBALANCE` | ? | ? | Message to tell the player how many crowns the character they are editing has |
| ? | `MSG_CROWNSBUYCONFIRM` | ? | ? | Server to client |
| ? | `MSG_CROWNSBUYREQUEST` | C→S | ? | Crowns buy request from client to server |
| ? | `MSG_CROWNSERVICESOPEN` | ? | ? | From server to client with crowns services title |
| ? | `MSG_CSRCROWNBALANCE` | ? | ? | Message to tell the CSR how many crowns the character they are editing has |
| ? | `MSG_CSR_REQUEST_BLOBS` | ? | ? | Client and server message to request and send blobs for CSR. |
| ? | `MSG_DELIVERYINVOICEREQUESTBANK` | C→S | ? | Client requests bank for the Delivery Invoice. |
| ? | `MSG_DELIVERYINVOICETRANSFEROBJECTSFROMSTORAGETOBANK` | C→S | ? | Client requests transfer of objects in bank storage to the bank |
| ? | `MSG_DISMISSTUTORIALTIP` | S→C | ? | Server sends this message to dismiss a tutorial tip |
| ? | `MSG_DONESHOPPING` | C→S | ? | Client Tells Server to leave Shop state |
| ? | `MSG_DUELSIMRESULT` | ? | ? | Result of a duel simulation |
| ? | `MSG_DYECONFIRM` | ? | ? | server to client confirming dye success |
| ? | `MSG_DYEREQUEST` | C→S | ? | Send item to dye from client to server |
| ? | `MSG_DYESHOPOPEN` | ? | ? | From server to client, includes dye shop title |
| ? | `MSG_ELIXIRSTATECHANGE` | S→C | ? | Tell the client of an elixir state change |
| ? | `MSG_ENCOUNTERDIALOG` | ? | ? | Notify other party members of encounter dialog |
| ? | `MSG_ENERGYBUYREQUEST` | C→S | ? | Energy buy request from client to server |
| ? | `MSG_ENERGYSHOPOPEN` | ? | ? | From server to client or server to client, request to open energy shop |
| ? | `MSG_ENTERMINIGAME` | S→C | ? | server tells client a minigame has started |
| ? | `MSG_EXITCONFIRMTELEPORT` | ? | ? | Message that allows the client to confirm an exit teleport. |
| ? | `MSG_EXPANDPVPSEARCH` | ? | ? | handles a client message to the pvp systemto expand their search range, either team or match |
| ? | `MSG_FREETOURNEYCREDITINFO` | S→C | ? | Request for a check to see if we have a free tourney credit and send it back to the client |
| ? | `MSG_GETSNACKLIST` | ? | ? | Request the snack list from the server (WEB ONLY) |
| ? | `MSG_GETSUBSCRIBERONLYITEMS` | C→S | ? | The Client asks the server to send the list of subscriber-only items |
| ? | `MSG_GETTIMEDACCESSPASSES` | C→S | ? | Client asks for timed access passes |
| ? | `MSG_GOHOME` | ? | ? | Tell server that player wishes to be teleported to the world home (Hub). |
| ? | `MSG_GOTODORM` | ? | ? | Tell server that player wishes to be teleported to their dorm room. |
| ? | `MSG_GOTOFRIENDLYPLAYER` | ? | ? | Request to teleport to the position of a friendly player. |
| ? | `MSG_GROUPQUESTCREDIT` | S→C | ? | Server tells client to display group quest message |
| ? | `MSG_INTERACTAVAILABLEQUEST` | ? | ? | Ask for the dialog on a specific quest |
| ? | `MSG_INTERACTCOMPLETEGOAL` | ? | ? | Ask for the dialog to complete a persona goal |
| ? | `MSG_INTERACTUNDERWAYQUEST` | ? | ? | Ask for the dialog on an underway quest |
| ? | `MSG_INVTOBANKCONFIRM` | S→C | ? | Server tells client confirmed |
| ? | `MSG_ITEMDROP` | ? | ? | Notification when an item can not be added to inventory or bank |
| ? | `MSG_ITEMLOCK` | ? | ? | Client request to server to set item lock flag |
| ? | `MSG_ITEMOVERFLOWTOBANK` | S→C | ? | Server sends this message when an item overflows to the bank. |
| ? | `MSG_LEADERBOARDFRIENDREQUEST` | ? | ? | Request for the list of data of friends only |
| ? | `MSG_LEADERBOARDREQUEST` | ? | ? | Client request for one page of leaderboard data sorted appropriately |
| ? | `MSG_LEADERBOARDRESPONSE` | ? | ? | Return data from the server |
| ? | `MSG_LEASH` | ? | ? | Message from the server telling users a player leashed or un-leashed an object |
| ? | `MSG_LEASHOFFSET` | ? | ? | Message from the server telling users a leashed object changed its offset |
| ? | `MSG_LEAVEADVENTUREPARTY` | S→C | ? | Server tells client that they've left an adventure party |
| ? | `MSG_LEAVEMINIGAME` | S→C | ? | server tells client a minigame has ended |
| ? | `MSG_LEAVESIGILTIMERWAITING` | C→S | ? | Client sends message to server saying the player wants to leave the countdown |
| ? | `MSG_LEMURIASTATUS` | S→C | ? | Server tells client to start the Lemuria Game |
| ? | `MSG_LEVELUP` | ? | ? | This player has gained a new level |
| ? | `MSG_LOGCLIENTRESOLUTION` | ? | ? | Message sent from the client during login to log the resolution |
| ? | `MSG_LOGOFFER` | ? | ? | Client to Server, log offer for player to purchase something |
| ? | `MSG_LOGPATCHCLIENTPATCHTIME` | ? | ? | Message sent from the client during login to log the patch client patch time |
| ? | `MSG_LOOT` | ? | ? | Send down information about loot gained |
| ? | `MSG_MINIGAMEKIOSK` | ? | ? | Tell client to open minigame kiosk HUD |
| ? | `MSG_MINIGAMEREWARDS` | ? | ? | Tell client to display rewards |
| ? | `MSG_MINIGAMESELECT` | C→S | ? | Tell server which minigame the client wants to join |
| ? | `MSG_MINIGAMETIMEREND` | S→C | ? | Server tells client to turn off the timer |
| ? | `MSG_MINIGAMETIMERSTART` | S→C | ? | Server tells client to start the timer |
| ? | `MSG_MOVEBANKTOBANK` | ? | ? | Transfering between bank and shared bank or vice versa |
| ? | `MSG_MOVEBANKTOINV` | C→S | ? | Client tells server to move item from Bank to Inventory |
| ? | `MSG_MOVEINVTOBANK` | C→S | ? | Client tells server to move item from Inventory to Bank |
| ? | `MSG_NEWTITLE` | ? | ? | Tell everyone about your cool new title. |
| ? | `MSG_NOTIFYSCHOOLFOCUS` | ? | ? | Inform of new primary school of focus |
| ? | `MSG_OPENBANK` | ? | ? | Sever tells client to open bank hud |
| ? | `MSG_PAID_LOOT_CROWNS_BALANCE` | ? | ? | Sent from server to tell client their crown balance |
| ? | `MSG_PAID_LOOT_ROLL_ERROR` | ? | ? | Tell the client that an error occurred |
| ? | `MSG_PAID_LOOT_ROLL_PROMPT` | ? | ? | Tell the client to open the PLR window |
| ? | `MSG_PAID_LOOT_ROLL_RESPONSE` | C→S | ? | Sent from client to server to indicate whether to use it or not |
| ? | `MSG_PAID_LOOT_ROLL_RESULT` | S→C | ? | Sent from server to tell client of roll results |
| ? | `MSG_PATCHINGBLOCKED` | C→S | ? | Client tells the server the player went to a zone not downloaded yet |
| ? | `MSG_PCS_CACHESEGREQSSUMMARY_REQUEST` | C→S | ? | Sent from client to server so that server would cache the crowns shop segmentation requirnments summary |
| ? | `MSG_PCS_LIST_REQUEST` | C→S | ? | Sent from client to server to request the permanent crowns shop item list |
| ? | `MSG_PCS_LIST_RESPONSE` | ? | ? | Sends the lists of items from the server to client |
| ? | `MSG_PCS_PATCH` | ? | ? | Requests the updated crown shop template data |
| ? | `MSG_PCS_PRICE_LOCK_REQUEST` | C→S | ? | Sent from client when an item is selected to lock in the price |
| ? | `MSG_PCS_PRICE_LOCK_RESPONSE` | S→C | ? | Server sends the current locked price for the item about to be purchased |
| ? | `MSG_PCS_PURCHASE_REQUEST` | C→S | ? | Client sends confirmation of buying price locked item |
| ? | `MSG_PCS_PURCHASE_RESPONSE` | S→C | ? | Server sends result of transaction |
| ? | `MSG_PCS_SEGDATA_REQUEST` | C→S | ? | Sent from client to server to request the crowns shop user segmentation data |
| ? | `MSG_PCS_SEGDATA_RESPONSE` | ? | ? | Sends the crowns shop user segmentation data from the server to client |
| ? | `MSG_PCS_UPDATEUSERWISHLIST` | C→S | ? | Update the user crowns shop wishlist data from client to server or server to everyone in range |
| ? | `MSG_PETGAMEKIOSK` | ? | ? | Tell client to open pet game kiosk HUD |
| ? | `MSG_PETHATCHCREATE` | ? | ? | Initiate a pet hatching from one player to another |
| ? | `MSG_PETHATCHJOINSTATUS` | C→S | ? | sent both ways from client and server to signify if a player is joined to the pet hatch instance |
| ? | `MSG_PETHATCHREADYSTATUS` | C→S | ? | sent both ways from client and server to signify if a player is ready to trade |
| ? | `MSG_PETHATCHREQUEST` | ? | ? | Send trade request from server to client |
| ? | `MSG_PETHATCHRESULT` | ? | ? | Sent from server with a description of what happened |
| ? | `MSG_PETRENAMECONFIRM` | ? | ? | server to client confirming pet rename |
| ? | `MSG_PETRENAMEREQUEST` | C→S | ? | Send pet item with new name from client to server |
| ? | `MSG_PLAYERARRIVED` | ? | ? | Message notifying the server that the player has reached the end of a carpet ride |
| ? | `MSG_PLAYERWIZBANG` | C→S | ? | Client telling server to put or take off wizbang on player |
| ? | `MSG_PLAYMUSIC` | ? | ? | Tell the client to play music |
| ? | `MSG_POTIONBUYCONFIRM` | ? | ? | Server to client |
| ? | `MSG_POTIONBUYREQUEST` | C→S | ? | Potion buy request from client to server |
| ? | `MSG_POTIONSHOPOPEN` | ? | ? | From server to client with potion shop title |
| ? | `MSG_PRELEADERBOARD` | ? | ? | Informs the client which GUI window to create |
| ? | `MSG_PREMIUMCONTENT` | ? | ? | Sent from server when a request to purchase premium content is needed |
| ? | `MSG_PREPVPKIOSK` | ? | ? | Basic information or request on a kios, prior to sending full info |
| ? | `MSG_PVPCONFIRM` | ? | ? | Request and acknowledgement to go immediately to the match |
| ? | `MSG_PVPCONFIRMTOURNEY` | ? | ? | Sending a request from the tournament server -> zone server -> client to confirm buying and joining a sanction |
| ? | `MSG_PVPCONSUMEPVPTOURNEYCURRENCY` | ? | ? | Sending a message to the zone server to consume pvp tourney currency - the player is on from the tournament se |
| ? | `MSG_PVPINTENT` | ? | ? | Requesting to join, leave, create or host a PvP match |
| ? | `MSG_PVPMATCHREQUEST` | ? | ? | Response from server if request was valid or not |
| ? | `MSG_PVPQUEUE` | ? | ? | Sending a matchactor list from the tournament server -> zone server -> client |
| ? | `MSG_PVPREGISTERFAILED` | S→C | ? | Registering for a bracket tourney failed, send a message to the client |
| ? | `MSG_PVPUPDATEREQUEST` | ? | ? |  |
| ? | `MSG_QUESTDIALOG` | ? | ? | Notification of  dialog for a quest from the server. |
| ? | `MSG_QUESTFINDEROPTION` | ? | ? | Client request to server to set quest finder flag |
| ? | `MSG_QUESTREWARDS` | ? | ? | Send down info about loot awarded by a quest |
| ? | `MSG_QUICKSELLREQUESTBANK` | C→S | ? | Client requests bank for the Quick Sell. |
| ? | `MSG_REAGENTADD` | S→C | ? | Notifying the client of a brand new reagent |
| ? | `MSG_REAGENTREMOVE` | ? | ? | Notifying the client to drop a reagent |
| ? | `MSG_REAGENTREMOVEREQUEST` | ? | ? | Notifying the server to drop a reagent |
| ? | `MSG_REAGENTUPDATE` | ? | ? | The quantity of a reagent stack has changed |
| ? | `MSG_RECIPEADD` | S→C | ? | Notifying the client of a new recipe |
| ? | `MSG_RECIPEREMOVE` | ? | ? | Notifying the client to drop a recipe |
| ? | `MSG_REGISTRAR` | ? | ? | Send down info on what titles/focus |
| ? | `MSG_REMOVESPELLFROMBOOK` | ? | ? | Update the user's spellbook by removing a spell from it |
| ? | `MSG_REMOVESPELLFROMDECK` | ? | ? | Update the user's deck by removing a spell from it |
| ? | `MSG_REMOVETREASURESPELLFROMBOOK` | ? | ? | Update the user's treasure book by removing a spell from it |
| ? | `MSG_REMOVETREASURESPELLFROMDECK` | ? | ? | Update the user's deck by removing a treasure card from it adds it back into the book |
| ? | `MSG_REMOVETREASURESPELLFROMVAULT` | ? | ? | Destroys a treasure card |
| ? | `MSG_RENTALUPDATE` | ? | ? | Tell the client that something happened with the rental item |
| ? | `MSG_REQUESTACTIVEMAPQUESTS` | C→S | ? | Client requests active quests for current map. |
| ? | `MSG_REQUESTADVENTUREPARTY` | C→S | ? | Client requests adventure party info |
| ? | `MSG_REQUESTCOMBATSIGILS` | C→S | ? | The client asks the server for a list of combat sigils in the current zone |
| ? | `MSG_REQUESTCREATEADVENTUREPARTY` | C→S | ? | Client requests server create an adventure party message |
| ? | `MSG_REQUESTFRIENDFINDERCODE` | ? | ? | Ask for a code that allows friends to find each other in other KingsIsle games. |
| ? | `MSG_REQUESTFRIENDLYPLAYERQUEST` | C→S | ? | Client requests that server sends a friendly players mainline quest |
| ? | `MSG_REQUESTFRIENDLYPLAYERQUEST2` | ? | ? | Chat server requests quest name from zone server |
| ? | `MSG_REQUESTFRIENDLYPLAYERS` | C→S | ? | Client requests that server send a list of friendly players |
| ? | `MSG_REQUESTHOUSETELEPORT` | S→C | ? | Server tells client to patch a non housing house zone. |
| ? | `MSG_REQUESTJOINADVENTUREPARTY` | C→S | ? | Client requests joining an adventure party |
| ? | `MSG_REQUESTLEAVEADVENTUREPARTY` | C→S | ? | Client requests leaving an adventure party |
| ? | `MSG_REQUESTNEXTCLOSESTQUEST` | C→S | ? | Client requests quest for quest finder. |
| ? | `MSG_REQUESTPRIVACYOPTIONS` | C→S | ? | Client has requested the privacy options about a character |
| ? | `MSG_REQUESTPVPACTOR` | ? | ? | Requesting a zone server to create a PvPActor for a characterID and send it to the tournament server |
| ? | `MSG_REQUESTPVPKIOSK` | ? | ? | Client to server requesting the pvp kiosk hud |
| ? | `MSG_REQUESTQUESTDIALOG` | ? | ? | Request dialog for a quest from the server. |
| ? | `MSG_REQUESTQUICKSELL` | C→S | ? | Client requests the quick sell shop |
| ? | `MSG_REQUESTTEAMUPINFO` | C→S | ? | Client requests team up info |
| ? | `MSG_REQUESTTOGGLELOCKITEM` | C→S | ? | Client requests inventory lock/unlock. Server notifies client. |
| ? | `MSG_REQUESTVOLUNTEERINFO` | ? | ? | Used by Team Help Volunteers to send info about worlds to volunteer in |
| ? | `MSG_RESPECCONFIRM` | ? | ? | Server to client |
| ? | `MSG_RESPONSEPRIVACYOPTIONS` | ? | ? | Server is providing privacy options about a character |
| ? | `MSG_RIDEMOUNT` | ? | ? | Message from the server telling users a player is a rider on a mount |
| ? | `MSG_SEAMSTRESSOPEN` | ? | ? | From server to client with crowns services title |
| ? | `MSG_SENDFRIENDFINDERCODE` | ? | ? | Sending down a code generated that can be used to find a friend in another KingsIsle game. |
| ? | `MSG_SENDTALENTDATACSR` | ? | ? | Sent from server to client for csr to see talents. |
| ? | `MSG_SETDECKNAME` | ? | ? | Client request to server to store deck name in pattern. |
| ? | `MSG_SETDONTALLOWFRIENDFINDERCODES` | ? | ? | Client request to server to set dont allow friend finder codes flag |
| ? | `MSG_SETFRIENDLYPLAYER` | C→S | ? | Client requests that server set friendly player status |
| ? | `MSG_SETRENTALTIMER` | S→C | ? | Server informing client that a rental timer has started. |
| ? | `MSG_SETVOLUNTEERFLAG` | S→C | ? | Server tells clients to display volunteer flag |
| ? | `MSG_SHAREDBANKDELETEREAGENTORPETSNACK` | C→S | ? | Client tells server to delete (full quntity or by partial quntity) reagent or petsnack item from SharedBank |
| ? | `MSG_SHAREDBANKDELETEREAGENTORPETSNACKCONFIRM` | S→C | ? | Server tells client confirmed |
| ? | `MSG_SHOPBUYCONFIRM` | ? | ? | Send confirm from server to client |
| ? | `MSG_SHOPBUYREQUEST` | C→S | ? | Send item to buy from client to server |
| ? | `MSG_SHOPLIST` | ? | ? | Send list of items can buy from server to client |
| ? | `MSG_SHOPSELLCONFIRM` | ? | ? | Send item sold from server to client |
| ? | `MSG_SHOPSELLREQUEST` | C→S | ? | Send item to sell from client to server |
| ? | `MSG_SHOWCASEDSTOREITEMINFO` | ? | ? | Requesting more information about items in a specific store |
| ? | `MSG_SHOWCLIENTMESSAGEBOX` | S→C | ? | Server sends title and message to display to user |
| ? | `MSG_SHOWGUI` | ? | ? | Server to Client to display a window |
| ? | `MSG_SNACKLIST` | ? | ? | Response to the GetSnackList message (WEB ONLY) |
| ? | `MSG_SPELLLIST` | ? | ? | Update of a players' Spellbook List from the server |
| ? | `MSG_SPELLTRAINCOMPLETE` | ? | ? | tell user a given training option is finished |
| ? | `MSG_STARTRIDE` | ? | ? | Message from the client letting the server know we've started a ride and want a time update |
| ? | `MSG_STITCHITEMS` | ? | ? | Purchase a stitched item with crowns. |
| ? | `MSG_STITCHITEMSCONFIRM` | S→C | ? | Confirmation message to the client that tells if the sticthing was successful |
| ? | `MSG_STORAGECLIENTADD` | S→C | ? | Server tells client add bank/wardrobe item |
| ? | `MSG_STORAGECLIENTREMOVE` | S→C | ? | Server tells client remove bank/wardrobe item |
| ? | `MSG_SUBMITCOMBATSIGILS` | S→C | ? | The server sends a list of combat sigil positions to the client |
| ? | `MSG_SUBSCRIBERONLYITEMS` | S→C | ? | The server sends to the client the list of subscriber-only items |
| ? | `MSG_TIMEDACCESSPASSES` | S→C | ? | Server sends client the timed access passes and time left |
| ? | `MSG_TRADE_CHANGE_ITEM` | C→S | ? | sent both ways from client and server to add/remove items |
| ? | `MSG_TRADE_CHANGE_MONEY` | C→S | ? | sent both ways from client and server to signify if a player is ready to trade |
| ? | `MSG_TRADE_CREATE` | C→S | ? | Initiate a trade from client to server |
| ? | `MSG_TRADE_JOIN_STATUS` | C→S | ? | sent both ways from client and server to signify if a player is joined to the trade instance |
| ? | `MSG_TRADE_READY_STATUS` | C→S | ? | sent both ways from client and server to signify if a player is ready to trade |
| ? | `MSG_TRADE_REQUEST` | ? | ? | Send trade request from server to client |
| ? | `MSG_TRADE_RESULT` | ? | ? | Sent from server with a description of what happened |
| ? | `MSG_TRAIN` | ? | ? | Ask to train a given training option |
| ? | `MSG_TREASUREBUY` | C→S | ? | treasure card buy request from client to server |
| ? | `MSG_TREASUREBUYCONFIRM` | ? | ? | Confirm treasure card purchase.  From Server to Client. |
| ? | `MSG_TREASURESHOPLIST` | S→C | ? | Send list from server to client of treasure cards the player can buy |
| ? | `MSG_TUTORIALEVENT` | ? | ? | Sent from server when a tutorial tip needs to be displayed. |
| ? | `MSG_UNSTITCHITEMS` | ? | ? | Unstitch an item with crowns. |
| ? | `MSG_UNSTITCHOPEN` | ? | ? | From server to client with crowns services title |
| ? | `MSG_UPDATEARENAPOINTS` | ? | ? | Add or subtract arena points |
| ? | `MSG_UPDATEFRIENDLYPLAYERWORLDS` | ? | ? | Chat server updates zone servers with a list of worlds that contain friendly players |
| ? | `MSG_UPDATEFRIENDLYWORLD` | ? | ? | Zone server updates client with friend players in world status |
| ? | `MSG_UPDATEGENDER` | ? | ? | The player has changed gender via CSR |
| ? | `MSG_UPDATEGOLD` | ? | ? | Update your gold and max gold |
| ? | `MSG_UPDATEHEALTH` | ? | ? | Update any character's health value |
| ? | `MSG_UPDATEMANA` | ? | ? | Update your mana and max mana |
| ? | `MSG_UPDATEPOTIONS` | S→C | ? | New info about potions sent to the client |
| ? | `MSG_UPDATEPOWERPIP` | ? | ? | Update your power pip chance |
| ? | `MSG_UPDATEPRIVACYOPTIONS` | ? | ? | Client is updating the server with the new privacy options |
| ? | `MSG_UPDATESCHOOL` | ? | ? | The player has either advanced in a school or gained a whole new one |
| ? | `MSG_UPDATESHADOWPIPRATING` | ? | ? | Update your shadow pip rating |
| ? | `MSG_UPDATETRAINING` | ? | ? | Training points have been spent |
| ? | `MSG_UPDATEVOLUNTEERINFO` | ? | ? | Send volunteer info to chat server |
| ? | `MSG_UPDATEXP` | ? | ? | The player has gotten xp in the given school |
| ? | `MSG_USEFRIENDFINDERCODE` | ? | ? | Ask that chat server to bind a user with another user who has redeemed the same FriendFinder code. |
| ? | `MSG_USEFRIENDFINDERCODERESPONSE` | S→C | ? | Sent to the client after a FriendFinder code is submitted.
        It describes what happened (if the cod was  |
| ? | `MSG_USEPOTION` | ? | ? | Ask the server to consume apotion |
| ? | `MSG_USERECIPE` | ? | ? | Use a recipe to fill a crafting slot (to client, error or success) |
| ? | `MSG_VOLUNTEERREQUEST` | ? | ? | Chat server request for client to add team up player |
| ? | `MSG_VOLUNTEERTEAMHELPCOMPLETE` | S→C | ? | Zone server tells chat server that player is done volunteering |
| ? | `MSG_VOLUNTEERTEAMHELPJOIN` | S→C | ? | Chat server tells zone server about a volunteer player joining a team |
| ? | `MSG_WIZGAMESTATS` | ? | ? | Contains a serialized block that represents the WizGameStats for a mob. |
| ? | `MSG_WIZINVENTORYCLIENTADD` | S→C | ? | Server tells client add wiz inventory item |
| ? | `MSG_WIZINVENTORYCLIENTREMOVE` | S→C | ? | Server tells client remove wiz inventory item |
| ? | `MSG_WORLDTELEPORTLIST` | ? | ? | Send list of available worlds from server to client |
| ? | `MSG_WORLDTELEPORTREQUEST` | C→S | ? | Send world teleport destination from client to server |

## Binary-only MSG_* names (no XML def shipped)

These appear as registry strings in the exe (older/removed or server-only messages):

- `MSG_ADDCROWNSREWARDSEVENT`
- `MSG_ADDSPELLFUSIONTODECK`
- `MSG_ADVANCESEASONPASS`
- `MSG_ADVENTUREPARTSETPURPOSE`
- `MSG_ADVENTUREPARTYADDTOKIOSK`
- `MSG_ADVENTUREPARTYASKTOJOIN`
- `MSG_AISMessage`
- `MSG_ATHANORARRIVAL`
- `MSG_AccessPassBuyConfirm`
- `MSG_AccessPassDeclined`
- `MSG_AccessPassOffer`
- `MSG_AccessPassPurchase`
- `MSG_AccessPassRejected`
- `MSG_ActorDialog`
- `MSG_AddCSRRequestFishList`
- `MSG_AddEffect`
- `MSG_AddGuildInventoryItem`
- `MSG_AddInstanceFish`
- `MSG_AddObject`
- `MSG_AddParticle`
- `MSG_AddPlayerToBasicChatChannel`
- `MSG_AddQuestFinder`
- `MSG_AddRequestAllFish`
- `MSG_AddRequestFishHistory`
- `MSG_AddSpellToBook`
- `MSG_AddSpellToDeck`
- `MSG_AddTreasureSpellToBook`
- `MSG_AddTreasureSpellToDeck`
- `MSG_AddZoneTimer`
- `MSG_AddZoneToken`
- `MSG_AdvPvPEloData`
- `MSG_AdvPvPLeaderboardData`
- `MSG_AdvPvPLeaderboardDataRequest`
- `MSG_AdvanceSeasonPass`
- `MSG_AdventurePartyAskAddToKiosk`
- `MSG_AdventurePartyAskToJoin`
- `MSG_AdventurePartyMessage`
- `MSG_Aggro`
- `MSG_AlchemyStation`
- `MSG_AllowLeavePvP`
- `MSG_ArenaError`
- `MSG_AtEssenceLimit`
- `MSG_AthanorArrival`
- `MSG_AttachFailed`
- `MSG_AuctionHouseCSRMessage`
- `MSG_AuctionHouseContents`
- `MSG_AuctionHouseMoreAcknowledgement`
- `MSG_AuctionHouseUpdate`
- `MSG_AuctionRequestBank`
- `MSG_AuctionResponse`
- `MSG_AuditAtticResults`
- `MSG_BANKCOUNT`
- `MSG_BATTLECARDBUY`
- `MSG_BATTLECARDSHOPLIST`
- `MSG_BATTLECARDTRASH`
- `MSG_BATTLEGROUNDPOLYMORPHIMPROVEREQ`
- `MSG_BATTLEGROUNDQUEUEGROUP`
- `MSG_BATTLEGROUNDQUEUEPLAYER`
- `MSG_BATTLEGROUNDQUEUEUPDATE`
- `MSG_BGISPOLYMORPHUNLOCKEDREQUEST`
- `MSG_BGIsPolymorphUnlockedResponse`
- `MSG_BGOpenPolymorphSelect`
- `MSG_BGPOIUpdate`
- `MSG_BGPlayerStatsUpdate`
- `MSG_BGPlayerSync`
- `MSG_BGPlayerSyncStatus`
- `MSG_BGQueueStatus`
- `MSG_BGResetStats`
- `MSG_BGSELECTPOLYMORPHDONE`
- `MSG_BGSELECTPOLYMORPHREQUEST`
- `MSG_BGSelectPolymorphResponse`
- `MSG_BGSigilProxyEvent`
- `MSG_BUYSEASONPASS`
- `MSG_BadgeSegment`
- `MSG_Badges`
- `MSG_BanResponse`
- `MSG_Ban_Rsp`
- `MSG_BankCount`
- `MSG_BankDeleteConfirm`
- `MSG_BankToBankConfirm`
- `MSG_BankToInvConfirm`
- `MSG_BasicChatChannelErrorMessage`
- `MSG_BasicChatChannelUpdateCooldown`
- `MSG_BattleBookAdd`
- `MSG_BattleBookClear`
- `MSG_BattleBookRating`
- `MSG_BattleBookRemove`
- `MSG_BattleCardBuyConfirm`
- `MSG_BattleCardShopList`
- `MSG_BattlegroundEnd`
- `MSG_BattlegroundPolymorphImproveResp`
- `MSG_BattlegroundPolymorphImprovement`
- `MSG_BattlegroundQueueGroupJoined`
- `MSG_BattlegroundQueueGroupStatus`
- `MSG_BattlegroundQueueStats`
- `MSG_BattlegroundQueueUpdate`
- `MSG_BattlegroundShowCompass`
- `MSG_BattlegroundTimeAdjust`
- `MSG_BattlegroundUpdatePoints`
- `MSG_BeneficialLuckUpdate`
- `MSG_BracketReport`
- `MSG_BuddyDrop`
- `MSG_BuddyEntry`
- `MSG_BuddyListComplete`
- `MSG_BuddyRequestAccept`
- `MSG_BuddyRequestAdd`
- `MSG_BuddyRequestDeny`
- `MSG_BuddyRequestError`
- `MSG_BuddyStats`
- `MSG_BuddyStatusUpdate`
- `MSG_BugSubmitResponse`
- `MSG_BuyEnergyConfirm`
- `MSG_BuyIslandSpaceConfirm`
- `MSG_BuyPetElixirConfirm`
- `MSG_BuySeasonPass`
- `MSG_CANACQUIREGROUPELIXIR`
- `MSG_CANSEETIEREDSPELLGROUPS`
- `MSG_CANTRIPHOTCOLD`
- `MSG_CHANGEGROUPLEADER`
- `MSG_CHANGEPARTYNAME`
- `MSG_CHANGEPARTYOWNER`
- `MSG_CHANGERESPONSEPARTYMESSAGE`
- `MSG_CHECKCSR`
- `MSG_CHECKPARTYNAME`
- `MSG_CLAIMPERIODICOFFERS`
- `MSG_CLASSPROJECTCLAIMREWARD`
- `MSG_CLASSPROJECTREQUESTLEADERBOARD`
- `MSG_CLASSPROJECTREQUESTTELEPORT`
- `MSG_CLASSPROJECTUSECROWNS`
- `MSG_CLASSPROJECTUSETOKEN`
- `MSG_CLIENTREQUESTTEAMHELPWORLDINFO`
- `MSG_CLIENTZONED`
- `MSG_CONNECTIONSTATS`
- `MSG_CORE_PIIRADIALMENUEMOTE`
- `MSG_CREATEGUILDREQUEST`
- `MSG_CREATENEWEQUIPMENTSET`
- `MSG_CSRADDFISH`
- `MSG_CSRBankItems`
- `MSG_CSRBankItemsDone`
- `MSG_CSRCrownBalance`
- `MSG_CSRDeleteGift`
- `MSG_CSREditCharacter`
- `MSG_CSREditCharacterFailed`
- `MSG_CSRFinishedHouse`
- `MSG_CSRFinshedHouse`
- `MSG_CSRLoyaltyPageData`
- `MSG_CSRMailData`
- `MSG_CSRREQUESTFISHLIST`
- `MSG_CSRREQUESTGLOBALREGISTRY`
- `MSG_CSRREQUESTRENAMEINFO`
- `MSG_CSRReceiveGifts`
- `MSG_CSRRequestBlobs`
- `MSG_CSRRequestGlobalRegistry`
- `MSG_CSRRequestRenameInfo`
- `MSG_CSRSearchList`
- `MSG_CSRShowCommandScheduler`
- `MSG_CSRTRASHFISH`
- `MSG_CSRViewAccount`
- `MSG_CanAcquireGroupElixir`
- `MSG_CanAcquireWorldElixir`
- `MSG_CanSeeTieredSpellGroups`
- `MSG_CanceledPartyMessage`
- `MSG_CantripAffectedPlayer`
- `MSG_CantripEndLoop`
- `MSG_CantripHotCold`
- `MSG_CantripLevelUp`
- `MSG_CantripNoAggro`
- `MSG_CantripTutorialEffect`
- `MSG_CantripsResponse`
- `MSG_CantripsResponseError`
- `MSG_CantripsSigilSpell`
- `MSG_CastEffect`
- `MSG_CastRitual`
- `MSG_CastleGamesRequest`
- `MSG_CastleGamesRequestGameData`
- `MSG_CastleGamesTeleportRejected`
- `MSG_CastleMagicCantrip`
- `MSG_CastleMagicClear`
- `MSG_CastleMagicCurrentState`
- `MSG_CastleMagicRequestAllowPVP`
- `MSG_CastleMagicRequestRandom`
- `MSG_CastleMagicTutorial`
- `MSG_CastleMagicUpdateState`
- `MSG_CastleToursAddFavorite`
- `MSG_CastleToursAddResult`
- `MSG_CastleToursCSRResults`
- `MSG_CastleToursEnableRatingDisplay`
- `MSG_CastleToursGotoFriend`
- `MSG_CastleToursHallOfFame`
- `MSG_CastleToursHallOfFameRatings`
- `MSG_CastleToursHallOfFameResponse`
- `MSG_CastleToursLeaderboardResponse`
- `MSG_CastleToursPlayerBanned`
- `MSG_CastleToursPostRateHouse`
- `MSG_CastleToursPreAdd`
- `MSG_CastleToursRatingDisplay`
- `MSG_CastleToursRemoveResult`
- `MSG_CastleToursRequest`
- `MSG_CastleToursRequestLeaderboard`
- `MSG_CastleToursRequestMyCastleData`
- `MSG_CastleToursRequestMyCastles`
- `MSG_CastleToursTeleportPlayer`
- `MSG_CastleToursTeleportRejected`
- `MSG_CastleToursVisitCastle`
- `MSG_CastleToursVisitIgnored`
- `MSG_CatchOfTheDayOpen`
- `MSG_CatchSuccess`
- `MSG_ChangeGroupLeader`
- `MSG_ChangeZoneAdjectives`
- `MSG_ChannelChat`
- `MSG_ChannelSubscription`
- `MSG_CharacterCreateResponse`
- `MSG_CharacterDeleteResponse`
- `MSG_CharacterInfo`
- `MSG_CharacterList`
- `MSG_CharacterSelected`
- `MSG_ChatDiagnostics`
- `MSG_ChatError`
- `MSG_CheckPartyName`
- `MSG_CheckSubscription`
- `MSG_CheerCostMapUpdate`
- `MSG_ClaimPeriodicOffers`
- `MSG_ClassProjectRequestLeaderboard`
- `MSG_ClassProjectStartTime`
- `MSG_ClassProjectsCSRResults`
- `MSG_ClearAllCraftingSlots`
- `MSG_ClearAllInteractions`
- `MSG_ClearEquippedDeck`
- `MSG_ClearResumeInstance`
- `MSG_ClientNotifyText`
- `MSG_ClientTutorialEvent`
- `MSG_Client_Disconnect`
- `MSG_CombatAFK`
- `MSG_CombatActions`
- `MSG_CombatAdd`
- `MSG_CombatFlee`
- `MSG_CombatHand`
- `MSG_CombatHealth`
- `MSG_CombatLoaded`
- `MSG_CombatMatchResult`
- `MSG_CombatMoveSelection`
- `MSG_CombatPaused`
- `MSG_CombatPhase`
- `MSG_CombatPhaseForSpectators`
- `MSG_CombatPips`
- `MSG_CombatRemove`
- `MSG_CombatRevealHanging`
- `MSG_CombatStats`
- `MSG_CombatUpFirst`
- `MSG_CommH9`
- `MSG_Command`
- `MSG_CommandResult`
- `MSG_CompanionEffects`
- `MSG_CompleteGoal`
- `MSG_CompleteInstance2`
- `MSG_CompleteQuest`
- `MSG_ControlMusic`
- `MSG_ControlVisibility`
- `MSG_CraftingSlotAdd`
- `MSG_CraftingSlotCount`
- `MSG_CraftingSlotRemove`
- `MSG_CreateChannelResponse`
- `MSG_CreateCharacterResponse`
- `MSG_CreateGuildRequest`
- `MSG_CreateSetFailed`
- `MSG_CrownBalance`
- `MSG_CrownServicesOpen`
- `MSG_CrownShopEvent`
- `MSG_CrownShopLogging`
- `MSG_CrownShopOffer`
- `MSG_CrownsBuyConfirm`
- `MSG_CrownsRewardsTierReached`
- `MSG_CustomDict`
- `MSG_CustomRecord`
- `MSG_DECORATORBUDDYREQUEST`
- `MSG_DELETEEQUIPMENTSET`
- `MSG_DILEVELUPELIXIRTELEPORT`
- `MSG_DISetCheckSubscriptionPurchase`
- `MSG_DISetLevelUpElixirTeleport`
- `MSG_DONATEPET`
- `MSG_DailyPvPCompleted`
- `MSG_DailyPvPOpen`
- `MSG_DailyQuestCSRData`
- `MSG_DailyQuestCompleted`
- `MSG_DailyQuestEffect`
- `MSG_DailyQuestExplore`
- `MSG_DailyQuestOpen`
- `MSG_DebugQuestData`
- `MSG_DecoratorBuddyRequest`
- `MSG_DeleteCharacterResponse`
- `MSG_DeleteEquipmentSet`
- `MSG_DeleteGift`
- `MSG_DeleteObject`
- `MSG_DeleteSetsWithItem`
- `MSG_DeliveryInvoiceRequestBank`
- `MSG_DerbyEffectApply`
- `MSG_DerbyEffectRemove`
- `MSG_DerbyLocation`
- `MSG_DerbyPetEnergyInfo`
- `MSG_DerbyStatMod`
- `MSG_DerbySync`
- `MSG_DirectedChat`
- `MSG_DirectedChatByNameResponse`
- `MSG_DirectedChatFail`
- `MSG_DirectedQuickChat`
- `MSG_DirectedQuickChatExt`
- `MSG_Disconnect_Afk`
- `MSG_Disconnect_Login_Afk`
- `MSG_DismissTutorialTip`
- `MSG_DisplayCatchFish`
- `MSG_DisplayCaughtFish`
- `MSG_DisplayCollectedEssences`
- `MSG_DisplayEquipmentSlowDown`
- `MSG_DisplayHelpGUI`
- `MSG_DisplayMessage`
- `MSG_DisplayPetOnlyMessage`
- `MSG_DisplayZoneCounters`
- `MSG_DisposableDungeonNoOwner`
- `MSG_DownloadBrowser`
- `MSG_DownloadPackage`
- `MSG_DownloadPackageElement`
- `MSG_Duel`
- `MSG_DuelSimResult`
- `MSG_DyeConfirm`
- `MSG_DyeShopOpen`
- `MSG_DynaModBehavior_UpdateMods`
- `MSG_DynaModDump`
- `MSG_EMPTYGUILDTRASH`
- `MSG_ENDORSEMENTREQUEST`
- `MSG_EQUIPJEWELREQUEST`
- `MSG_EQUIPRECIPE`
- `MSG_EQUIPSET`
- `MSG_ElixirStateChange`
- `MSG_EmptyLotCheck`
- `MSG_EncounterDialog`
- `MSG_EndDuel`
- `MSG_EndFishingCast`
- `MSG_EndorseInfo`
- `MSG_EndorsementAck`
- `MSG_EndorsementRequest`
- `MSG_EnergyShopOpen`
- `MSG_EnterBeneficialObject`
- `MSG_EnterMinigame`
- `MSG_EnterState`
- `MSG_EnterTournamentFishResult`
- `MSG_EnvironmentalDamage`
- `MSG_EquipItem`
- `MSG_EquipJewelToItem`
- `MSG_EquipNewJewelToItem`
- `MSG_EquipRecipe`
- `MSG_EquipSet`
- `MSG_EquipmentBehavior_EquipItem`
- `MSG_EquipmentBehavior_PublicEquipItem`
- `MSG_EquipmentBehavior_PublicUnequipItem`
- `MSG_EquipmentBehavior_UnequipItem`
- `MSG_EquipmentSetCreated`
- `MSG_ExitBeneficialObject`
- `MSG_ExitConfirmTeleport`
- `MSG_FULLDYEREQUEST`
- `MSG_FadeControl`
- `MSG_FishTournamentLeaderBoardOpen`
- `MSG_FishTournamentLeaderBoardRequest`
- `MSG_FishTournamentOpen`
- `MSG_FishingCSRResults`
- `MSG_FishingLevelUp`
- `MSG_FishingSpellCast`
- `MSG_ForceDisconnect`
- `MSG_Force_Disconnect`
- `MSG_FulfillPromoCode`
- `MSG_GETITEMINFO`
- `MSG_GRANTGUILDBADGE`
- `MSG_GUILDITEMCONTROL`
- `MSG_GUILDOPENHOUSE`
- `MSG_GUILDUNLOCKREQUEST`
- `MSG_GUILDVISITORREQUEST`
- `MSG_GainPetXP`
- `MSG_GardenLevelUp`
- `MSG_GardeningCSRResults`
- `MSG_GardeningCastSpell`
- `MSG_GardeningCommandResponse`
- `MSG_GardeningHarvestPlantSecondSpring`
- `MSG_GardeningSpellFizzle`
- `MSG_GetNextWorld`
- `MSG_GiftRedeemed`
- `MSG_GoHomeConfirm`
- `MSG_GoalComplete`
- `MSG_GotoDormConfirm`
- `MSG_GotoPlayerConfirm`
- `MSG_GotoPlayerResponse`
- `MSG_GrantGuildBadge`
- `MSG_GroupQuestCredit`
- `MSG_GuildInfo`
- `MSG_GuildItemControl`
- `MSG_GuildMembership`
- `MSG_GuildMessage`
- `MSG_GuildOpenHouse`
- `MSG_GuildOpenHouseEnds`
- `MSG_GuildUnlockRequest`
- `MSG_GuildVisitorRequest`
- `MSG_HATCHMAKINGSREQUESTPREMIUMPETEXEMPTIONS`
- `MSG_HOLIDAYDATA`
- `MSG_HarassmentReport`
- `MSG_HatchMakingUpdateHatchDayPet`
- `MSG_HatchMakingUpdateHatchDayPet2`
- `MSG_HatchmakingCSRResults`
- `MSG_HatchmakingMessage`
- `MSG_HatchmakingRequestPremiumPetExemptions`
- `MSG_HatchmakingSearchResults`
- `MSG_HatchmakingStatus`
- `MSG_HatchmakingUseTome`
- `MSG_HideGUI`
- `MSG_HideHousingObject`
- `MSG_HostTourneyConfirm`
- `MSG_HousingGameRequestPoweruplocations`
- `MSG_HousingObjectNoPickup`
- `MSG_HousingZonePlayer`
- `MSG_HousingZonePlayerList`
- `MSG_INPERSONHATCHINGCHECK`
- `MSG_INTERACTION`
- `MSG_INVITEALLTOBASICCHATCHANNEL`
- `MSG_INVITETOBASICCHATCHANNEL`
- `MSG_IgnoreList`
- `MSG_InPersonHatchingCheck`
- `MSG_Infraction`
- `MSG_InteractableLockedMessage`
- `MSG_InteractiveMusicError`
- `MSG_InteractiveMusicInUse`
- `MSG_InteractiveMusicInUse2`
- `MSG_InvToBankConfirm`
- `MSG_InviteResponse`
- `MSG_InviteToBasicChatChannel`
- `MSG_IslandSpaceShopOpen`
- `MSG_ItemAcquisition`
- `MSG_ItemDrop`
- `MSG_ItemFinderHouseComplete`
- `MSG_ItemFinderRequestBank`
- `MSG_ItemFinderRequestHouse`
- `MSG_ItemIdentifierInfo`
- `MSG_ItemOverflowToBank`
- `MSG_JEWELSOCKETUNLOCKCOST`
- `MSG_JUMPH`
- `MSG_JewelSocketLockUpdate`
- `MSG_JewelSocketUnlockCost`
- `MSG_JoinBasicChatChannel`
- `MSG_JoinChannelResponse`
- `MSG_KHANDANCESTATUS`
- `MSG_KhanDanceStatus`
- `MSG_LAVALOCKSTATUS`
- `MSG_LOCKLEVEL`
- `MSG_LOGCLASSICMODE`
- `MSG_LOGCROWNSHOPOFFER`
- `MSG_LOGCSBATTLEREADYITEM`
- `MSG_LOGVIDEOCAPABILITIES`
- `MSG_LOYALTYCLAIMLOYALTYTOKENS`
- `MSG_LOYALTYPROGRAMFORDAILYSPIRAL`
- `MSG_LOYALTYSTORELISTREQUEST`
- `MSG_LOYALTYSTORE_PURCHASE_LOCK_REQUEST`
- `MSG_LOYALTYSTORE_PURCHASE_REQUEST`
- `MSG_Ladder`
- `MSG_LatestFileListV2`
- `MSG_LavaLockStatus`
- `MSG_LeaderboardResponse`
- `MSG_Leash`
- `MSG_LeashOffset`
- `MSG_LeaveAdventureParty`
- `MSG_LeaveChannelResponse`
- `MSG_LeaveMinigame`
- `MSG_LeaveServiceRange`
- `MSG_LeaveState`
- `MSG_LemuriaStatus`
- `MSG_LentPet`
- `MSG_LevelUp`
- `MSG_LockLevel`
- `MSG_LoginComplete`
- `MSG_Loot`
- `MSG_LoyaltyClaimLoyaltyTokensConfirm`
- `MSG_LoyaltyProgramForDailySpiral`
- `MSG_LoyaltyStorePurchaseLockResponse`
- `MSG_MAGICMIRRORREQUESTCHANGE`
- `MSG_MAPREQUIREMENTS`
- `MSG_MB_Move`
- `MSG_MB_MoveState`
- `MSG_MB_Teleport`
- `MSG_MINIGAMESTATUS`
- `MSG_MINIMAP_DATA`
- `MSG_MONSTERMAGICREQUESTCREATE`
- `MSG_MOVEEQUIPMENTSET`
- `MSG_MagicMirrorChangePlayer`
- `MSG_MagicMirrorShopOpen`
- `MSG_MailData`
- `MSG_MapRequirements`
- `MSG_MarkLocationResponse`
- `MSG_MatchMakerUpdate`
- `MSG_MatchResult`
- `MSG_MatchUpdate`
- `MSG_MinigameKiosk`
- `MSG_MinigameRewards`
- `MSG_MinigameStatus`
- `MSG_MinigameTimerEnd`
- `MSG_MinigameTimerStart`
- `MSG_ModifyZoneToken`
- `MSG_MonsterMagicLevelUp`
- `MSG_MonsterMagicRequestCreate`
- `MSG_MonsterMagicUseTome`
- `MSG_MonthlyGauntletCreditsClaimed`
- `MSG_MountTailorOpen`
- `MSG_MoveCorrection`
- `MSG_MoveGuildMuseumDoor`
- `MSG_MoveState`
- `MSG_Mute`
- `MSG_MuteResponse`
- `MSG_Mute_Rsp`
- `MSG_NPCInfo`
- `MSG_NPCSpeech`
- `MSG_NewMail`
- `MSG_NewObject`
- `MSG_NewSysStats`
- `MSG_NewTickCnt`
- `MSG_NewTitle`
- `MSG_NewTourneyRewards`
- `MSG_NextVersion`
- `MSG_NoFishSpace`
- `MSG_NotMuted`
- `MSG_NotifyChannelInstance`
- `MSG_NotifyGift`
- `MSG_NotifyItemForSetBonus`
- `MSG_NotifySchoolFocus`
- `MSG_ObjectInfoQuery`
- `MSG_OpenBank`
- `MSG_OpenCantripWindow`
- `MSG_OpenClassProjectPortal`
- `MSG_OpenItemFinder`
- `MSG_PATCHBEFORETELEPORT`
- `MSG_PCSListResponse`
- `MSG_PCSPriceLockResponse`
- `MSG_PCSPurchaseResponse`
- `MSG_PCSSegDataResponse`
- `MSG_PCSUpdateUserWishlist`
- `MSG_PERIODICSUBSCRIPTIONS`
- `MSG_PETELIXIRBUYREQUEST`
- `MSG_PETELIXIROPEN`
- `MSG_PETFEEDHAPPINESS`
- `MSG_PETGAMESKIP`
- `MSG_PETGAMESKIPFEED`
- `MSG_PHOTOTAKEN`
- `MSG_PIIRadialMenuPlayEmote`
- `MSG_PIIUPDATEEMOTESRADIALMENU`
- `MSG_PIIUpdateEmotesRadialMenu`
- `MSG_PIXIEPOSTMESSAGE`
- `MSG_PLATFORMSYNCPURCHASES`
- `MSG_POSTPARTYMESSAGE`
- `MSG_PROMOTEPROVISIONALPLAYER`
- `MSG_PVP5THAGECANJOINMATCH`
- `MSG_PVP5THAGEOPENPVPWINDOW`
- `MSG_PVP5thAgeCanJoinMatchResponse`
- `MSG_PVP5thAgeKioskRequest`
- `MSG_PVPDisabled`
- `MSG_PaidLootCrownsBalance`
- `MSG_PaidLootRollError`
- `MSG_PaidLootRollPrompt`
- `MSG_PaidLootRollResult`
- `MSG_PartyDisband`
- `MSG_PartyJoinFailed`
- `MSG_PartyJoinNotification`
- `MSG_PartyLeaveNotification`
- `MSG_PartyLevelUpUpdate`
- `MSG_PartyMultiPlayerMountEquipUpdate`
- `MSG_PartyMultiPlayerMountJoinUpdate`
- `MSG_PartyRequestJoin`
- `MSG_PartyRequestResponse`
- `MSG_PartyRequestTimeout`
- `MSG_PartySubmitMemberZones`
- `MSG_PartyUpdate`
- `MSG_PatchAddAttic`
- `MSG_PatchAddHousingObject`
- `MSG_PatchAquarium`
- `MSG_PatchBeforeTeleport`
- `MSG_PatchCastleMagic`
- `MSG_PatchDeleteAttic`
- `MSG_PatchDeleteHousingObject`
- `MSG_PatchEquipHousingObject`
- `MSG_PatchExtendedTile`
- `MSG_PatchGardening`
- `MSG_PatchHouse`
- `MSG_PatchHousingBreadCrumb`
- `MSG_PatchHousingGardeningShed`
- `MSG_PatchHousingGearVault`
- `MSG_PatchHousingJewelVault`
- `MSG_PatchHousingMusicObject`
- `MSG_PatchHousingSignObject`
- `MSG_PatchHousingTeleporterObject`
- `MSG_PatchHousingTrain`
- `MSG_PatchMonsterArena`
- `MSG_PatchMusicLoop`
- `MSG_PatchRemoveTextureRemap`
- `MSG_PatchTextureRemap`
- `MSG_PatchTintHousingObject`
- `MSG_PatchTreasureCardPoster`
- `MSG_PatchTreasureCardVault`
- `MSG_PatchUpdateHousingObject`
- `MSG_PeriodicSubscriptions`
- `MSG_PersonaComplete`
- `MSG_PetDerbyBuff`
- `MSG_PetDerbyCheer`
- `MSG_PetDerbyJumpDuck`
- `MSG_PetDerbyLap`
- `MSG_PetDerbyModifyStat`
- `MSG_PetDerbyMorale`
- `MSG_PetDerbyPhotoFinish`
- `MSG_PetDerbyPlayerLeft`
- `MSG_PetDerbySlow`
- `MSG_PetDerbySpeed`
- `MSG_PetDerbyStart`
- `MSG_PetDerbySwitchLane`
- `MSG_PetDerbySwitchLaneFail`
- `MSG_PetDerbyUseTalent`
- `MSG_PetEggMorphed`
- `MSG_PetElixirOpen`
- `MSG_PetEnergyMax`
- `MSG_PetEnergyTick`
- `MSG_PetFeedHappiness`
- `MSG_PetGameDance`
- `MSG_PetGameData`
- `MSG_PetGameDerbyResults`
- `MSG_PetGameDropBonus`
- `MSG_PetGameDropObject`
- `MSG_PetGameEnd`
- `MSG_PetGameEnding`
- `MSG_PetGameInit`
- `MSG_PetGameKiosk`
- `MSG_PetGameMaze`
- `MSG_PetGameSkip`
- `MSG_PetGameSnackFeedFailed`
- `MSG_PetGameSnackFeedSuccess`
- `MSG_PetGameStart`
- `MSG_PetHatchJoinRequest`
- `MSG_PetHatchJoinStatus`
- `MSG_PetHatchReadyStatus`
- `MSG_PetHatchRequest`
- `MSG_PetHatchResult`
- `MSG_PetHatched`
- `MSG_PetLevelUp`
- `MSG_PetMorphCanAfford`
- `MSG_PetMorphReady`
- `MSG_PetMorphSet`
- `MSG_PetMorphingSlot`
- `MSG_PetPowerWorldFailure`
- `MSG_PetRenameConfirm`
- `MSG_PetSnackAdd`
- `MSG_PetSnackRemove`
- `MSG_PetSnackUpdate`
- `MSG_PetTeleport`
- `MSG_PetTomePetAdded`
- `MSG_PetUpdateBehavior`
- `MSG_PhotomancyUseTome`
- `MSG_PhysicsForce`
- `MSG_PhysicsGrab`
- `MSG_PhysicsRelease`
- `MSG_PhysicsState`
- `MSG_PhysicsTorque`
- `MSG_PickUpAll`
- `MSG_PixiePostMail`
- `MSG_PlatformSyncPurchasesErr`
- `MSG_PlayCinematic`
- `MSG_PlayGraphic`
- `MSG_PlayInteractiveMusic`
- `MSG_PlayInteractiveMusic2`
- `MSG_PlayInteractiveMusicLoop`
- `MSG_PlayInteractiveMusicLooping`
- `MSG_PlayInteractiveMusicLooping2`
- `MSG_PlayMusic`
- `MSG_PlayPixiePostAnimation`
- `MSG_PlaySound`
- `MSG_PlayTrainSound`
- `MSG_PlayerBlackballedAlert`
- `MSG_PlayerHostableTourneyList`
- `MSG_PlayerInGuildCooldown`
- `MSG_PlayerStatueData`
- `MSG_PlayerStatueGroup`
- `MSG_PlayerStatueInspect`
- `MSG_PlayerTeleportingToFriend`
- `MSG_PotionBuyConfirm`
- `MSG_PotionShopOpen`
- `MSG_PreLeaderboard`
- `MSG_PrePvPKiosk`
- `MSG_PremiumContent`
- `MSG_PreventPlayAsPet`
- `MSG_PublicJewelSocketUpdate`
- `MSG_PvPBlock`
- `MSG_PvPBlockResponse`
- `MSG_PvPBlock_Rsp`
- `MSG_PvPBlocked`
- `MSG_PvPConfirm`
- `MSG_PvPConfirmHostTourney`
- `MSG_PvPConfirmTourney`
- `MSG_PvPStatueData`
- `MSG_PvPStatueInspect`
- `MSG_PvPTourneyHostingCredit`
- `MSG_PvPUpdateInfo`
- `MSG_PvpMatchRequest`
- `MSG_QUICKSELLREQUEST`
- `MSG_Query_Logout`
- `MSG_QuestComplete`
- `MSG_QuestDialog`
- `MSG_QuestOffer`
- `MSG_QuestRewards`
- `MSG_QuickSellRequest`
- `MSG_QuickSellRequestBank`
- `MSG_RAIDGATEUNLOCKREQUEST`
- `MSG_RAIDVISITORREQUEST`
- `MSG_RATEMYSTITCHADD`
- `MSG_RATEMYSTITCHCLAIMJUDGESCHOICE`
- `MSG_RATEMYSTITCHEREQUESTREMOVE`
- `MSG_RATEMYSTITCHHELP`
- `MSG_RATEMYSTITCHRATE`
- `MSG_RATEMYSTITCHREQUESTLEADERBOARD`
- `MSG_RATEMYSTITCHREQUESTOUTFITS`
- `MSG_READTUTORIALTIP`
- `MSG_RECLAIMPARTYNAME`
- `MSG_REMOVECROWNSREWARDSEVENT`
- `MSG_REMOVEPARTYMEMBER`
- `MSG_REMOVEPARTYMESSAGE`
- `MSG_REMOVEPLAYERFROMBASICCHATCHANNEL`
- `MSG_REQUESTARTIFACTLOCATION`
- `MSG_REQUESTBADGELEADERBOARDPAGE`
- `MSG_REQUESTBADGELOOT`
- `MSG_REQUESTBADGEREWARD`
- `MSG_REQUESTBATTLEGROUNDSLOOT`
- `MSG_REQUESTCLASSPROJECTINFO`
- `MSG_REQUESTCLASSPROJECTMONTHLYGAUNTLETINFO`
- `MSG_REQUESTCROWNSREWARDSEVENTS`
- `MSG_REQUESTDELETEMESSAGE`
- `MSG_REQUESTDONATEDPETLIST`
- `MSG_REQUESTENDORSEMENTSCORE`
- `MSG_REQUESTEXPLICITLOYALTYSTOREUPDATE`
- `MSG_REQUESTFALLBACK`
- `MSG_REQUESTGROUPFOLLOW`
- `MSG_REQUESTGROUPTELEPORT`
- `MSG_REQUESTGUILDACHIEVEMENTS`
- `MSG_REQUESTGUILDINVENTORY`
- `MSG_REQUESTGUILDMUSEUMDOOR`
- `MSG_REQUESTHATCHMAKINGADDPET`
- `MSG_REQUESTHATCHMAKINGFRIENDPETS`
- `MSG_REQUESTHATCHMAKINGHATCH`
- `MSG_REQUESTHATCHMAKINGHATCH2`
- `MSG_REQUESTHATCHMAKINGHATCHEDPET`
- `MSG_REQUESTHATCHMAKINGPETDATA`
- `MSG_REQUESTHATCHMAKINGPETS`
- `MSG_REQUESTHATCHMAKINGPETTYPES`
- `MSG_REQUESTHATCHMAKINGREMOVEPET`
- `MSG_REQUESTHATCHMAKINGSEARCHPETS`
- `MSG_REQUESTINPERSONHATCHINGCHANGE`
- `MSG_REQUESTJOINEVENTTEAM`
- `MSG_REQUESTMAINLINEAUDIT`
- `MSG_REQUESTMINIGAME`
- `MSG_REQUESTMONSTERTOME`
- `MSG_REQUESTNAMELOCALE`
- `MSG_REQUESTNEWBADGE`
- `MSG_REQUESTONDEMANDCONVERTEMOTESTOPIISYSTEM`
- `MSG_REQUESTPACKODDS`
- `MSG_REQUESTPERMISSIONCHANGE`
- `MSG_REQUESTPETTOME`
- `MSG_REQUESTPIIRADIALMENUPLAYEMOTE`
- `MSG_REQUESTPIXIEPOSTMESSAGE`
- `MSG_REQUESTPLAYERBADGE`
- `MSG_REQUESTPLAYERHOSTABNLETOURNEYLIST`
- `MSG_REQUESTQUESTFRIENDFINDER`
- `MSG_REQUESTRADIALADVENTURECHAT`
- `MSG_REQUESTRADIALADVENTUREQUICKCHAT`
- `MSG_REQUESTRADIALADVENTUREQUICKCHATEXT`
- `MSG_REQUESTRADIALFRIENDQUICKCHATEXT`
- `MSG_REQUESTRADIALTEAMUPCHAT`
- `MSG_REQUESTRADIALTEAMUPQUICKCHAT`
- `MSG_REQUESTRADIALTEAMUPQUICKCHATEXT`
- `MSG_REQUESTRECENTWIZARDS`
- `MSG_REQUESTRECYCLINGBIN`
- `MSG_REQUESTRENAMECHARACTER`
- `MSG_REQUESTSHOWPVPOPTION`
- `MSG_REQUESTSIGILSLOT`
- `MSG_REQUESTTEAMHELPINFO`
- `MSG_REQUESTTEAMHELPJOIN`
- `MSG_REQUESTTEAMUP`
- `MSG_REQUESTTSDONEPREPFORMP`
- `MSG_REQUESTTSMARKEDASUNTRAINED`
- `MSG_REQUESTTUTORIALTIPLOG`
- `MSG_REQUESTZONECLUSTERQUICKCHATEXT`
- `MSG_RESTOREORIGINALCASTLE`
- `MSG_RESUMEINSTANCETELEPORTPLAYER`
- `MSG_RIDABLEUPDATE`
- `MSG_RIDEOBJECT`
- `MSG_RIDERSLIST`
- `MSG_RadialChat`
- `MSG_RadialQuickChat`
- `MSG_RadialQuickChatExt`
- `MSG_RadialZoneClusterQuickChat`
- `MSG_RadialZoneClusterQuickChatExt`
- `MSG_RaidGateUnlockRequest`
- `MSG_RaidVisitorRequest`
- `MSG_RateMySitchPostRate`
- `MSG_RateMySitchRateFail`
- `MSG_RateMyStitchAdd`
- `MSG_RateMyStitchCSRResults`
- `MSG_RateMyStitchRate`
- `MSG_RateMyStitchRequest`
- `MSG_RateMyStitchRequestLeaderboard`
- `MSG_RateMyStitchRequestOutfits`
- `MSG_RawRecord`
- `MSG_RawText`
- `MSG_Rawrecord`
- `MSG_ReagentAdd`
- `MSG_ReagentRemove`
- `MSG_ReagentUpdate`
- `MSG_RealmInfoQuery`
- `MSG_RecallLocationConfirm`
- `MSG_ReceiveGifts`
- `MSG_ReceivePromotions`
- `MSG_RecipeAdd`
- `MSG_RecipeRemove`
- `MSG_ReclaimPartyName`
- `MSG_RedeemMailGiftResponse`
- `MSG_Registrar`
- `MSG_Reinteract`
- `MSG_ReleaseDelay`
- `MSG_ReloadTemplateDir`
- `MSG_RemoveEffect`
- `MSG_RemoveGoal`
- `MSG_RemoveGuildInventoryItem`
- `MSG_RemoveItemLocks`
- `MSG_RemoveObject`
- `MSG_RemoveParticle`
- `MSG_RemovePlayerFromBasicChatChannelUpdate`
- `MSG_RemoveQuest`
- `MSG_RemoveRecipe`
- `MSG_RemoveSpellFromBook`
- `MSG_RemoveSpellFromDeck`
- `MSG_RemoveTreasureSpellFromBook`
- `MSG_RemoveTreasureSpellFromDeck`
- `MSG_RemoveZoneTimer`
- `MSG_RemoveZoneToken`
- `MSG_RemovedParticle`
- `MSG_RentalUpdate`
- `MSG_ReqAskServer`
- `MSG_RequestActiveMapQuests`
- `MSG_RequestAdventureParty`
- `MSG_RequestArtifactLocation`
- `MSG_RequestAttic`
- `MSG_RequestBadgeLeaderboardPage`
- `MSG_RequestBadgeLoot`
- `MSG_RequestBadgeReward`
- `MSG_RequestBlobs`
- `MSG_RequestChatStats`
- `MSG_RequestClassProjectInfo`
- `MSG_RequestClassProjectMonthlyGauntletInfo`
- `MSG_RequestCreateAdventureParty`
- `MSG_RequestDeedZone`
- `MSG_RequestDonatedPetList`
- `MSG_RequestEndorsementScore`
- `MSG_RequestExplicitLoyaltyStoreUpdate`
- `MSG_RequestFriendlyPlayerQuest`
- `MSG_RequestFriendlyPlayers`
- `MSG_RequestGroupFollow`
- `MSG_RequestGroupTeleport`
- `MSG_RequestGuildAchievements`
- `MSG_RequestGuildInventory`
- `MSG_RequestGuildMuseumDoor`
- `MSG_RequestHatchmaking`
- `MSG_RequestHatchmakingFriendPets`
- `MSG_RequestHatchmakingHatchedPet`
- `MSG_RequestHatchmakingPetData`
- `MSG_RequestHatchmakingPetTypes`
- `MSG_RequestHatchmakingPets`
- `MSG_RequestHouseOwnerCharacterID`
- `MSG_RequestHouseTeleport`
- `MSG_RequestHouseTransferList`
- `MSG_RequestHousingZone`
- `MSG_RequestHousingZoneTeleport`
- `MSG_RequestInteractiveMusic`
- `MSG_RequestJoinAdventureParty`
- `MSG_RequestJoinEventTeam`
- `MSG_RequestLeaveAdventureParty`
- `MSG_RequestMagicWeavingTome`
- `MSG_RequestMaxFriends`
- `MSG_RequestMiniGame`
- `MSG_RequestMonsterTome`
- `MSG_RequestMuseumCurator`
- `MSG_RequestNameLocale`
- `MSG_RequestNameLocaleLogin`
- `MSG_RequestNextClosestQuest`
- `MSG_RequestPackOdds`
- `MSG_RequestPermissionChange`
- `MSG_RequestPetTome`
- `MSG_RequestPixiePostMessage`
- `MSG_RequestPlayerBadge`
- `MSG_RequestQuestFriendFinder`
- `MSG_RequestQuickSell`
- `MSG_RequestRadialAdventureChat`
- `MSG_RequestRadialAdventureQuickChat`
- `MSG_RequestRadialAdventureQuickChatExt`
- `MSG_RequestRadialFriendChat`
- `MSG_RequestRadialFriendQuickChat`
- `MSG_RequestRadialFriendQuickChatExt`
- `MSG_RequestRadialOwnerChat`
- `MSG_RequestRadialTeamUpChat`
- `MSG_RequestRadialTeamUpQuickChat`
- `MSG_RequestRadialTeamUpQuickChatExt`
- `MSG_RequestRecentWizards`
- `MSG_RequestRecyclingBin`
- `MSG_RequestRenameCharacter`
- `MSG_RequestRestoreState`
- `MSG_RequestSendAway`
- `MSG_RequestSession`
- `MSG_RequestTeamHelpFail`
- `MSG_RequestTeamHelpInfo`
- `MSG_RequestTeamHelpJoinFail`
- `MSG_RequestTeamUpInfo`
- `MSG_RequestTeleporterHousingConfirm`
- `MSG_RequestTeleporterHousingZone`
- `MSG_RequestToggleLockItem`
- `MSG_RequestTransition`
- `MSG_RequestTutorialTipLog`
- `MSG_RequestVolunteerInfo`
- `MSG_ResetZoneToken`
- `MSG_Respec`
- `MSG_RespecConfirm`
- `MSG_ResponsePrivacyOptions`
- `MSG_ResponseShowPVPOption`
- `MSG_RestoreCharResponse`
- `MSG_RestoreChar_Rsp`
- `MSG_RestoreOriginalCastle`
- `MSG_RidableUpdate`
- `MSG_RideMount`
- `MSG_RideObject`
- `MSG_RideObjectFull`
- `MSG_RideStarting`
- `MSG_RidersList`
- `MSG_RollCamera`
- `MSG_SANDBOXMESSAGE`
- `MSG_SELLMODIFIER`
- `MSG_SENDYESNOREPLY`
- `MSG_SEPIDIOUSARRIVAL`
- `MSG_SETBASICCHATCHANNELPUBLIC`
- `MSG_SETGROUPQUEST`
- `MSG_SETSKINTONEMESSAGE`
- `MSG_SETSTOREDMOUNT`
- `MSG_SOCIALKIOSKREQUEST`
- `MSG_STITCHMOUNTS`
- `MSG_SWITCHACTIVEQUEST`
- `MSG_SWITCHTOPET`
- `MSG_SandboxMessage`
- `MSG_Script`
- `MSG_SeamstressOpen`
- `MSG_Select_Badge`
- `MSG_SellFishOpen`
- `MSG_SellModifier`
- `MSG_SendBlob`
- `MSG_SendChatCode`
- `MSG_SendFriendFinderCode`
- `MSG_SendGUIMessage`
- `MSG_SendGoal`
- `MSG_SendHousingObjectStates`
- `MSG_SendInteractOptions`
- `MSG_SendNPCOptions`
- `MSG_SendQuest`
- `MSG_SendTalentDataCSR`
- `MSG_SendTrivia`
- `MSG_SepidiousArrival`
- `MSG_ServerError`
- `MSG_ServerInfo`
- `MSG_ServerInfo2`
- `MSG_ServerList`
- `MSG_ServerMessage`
- `MSG_ServerMove`
- `MSG_ServerShutdown`
- `MSG_ServerTeleport`
- `MSG_ServerTransfer`
- `MSG_SetAtticID`
- `MSG_SetBGPolymorphLevel`
- `MSG_SetBasicChatChannelPublic`
- `MSG_SetDeckArchmastery`
- `MSG_SetDuelTimer`
- `MSG_SetElixirTimer`
- `MSG_SetFishingPlayers`
- `MSG_SetFriendlyPlayer`
- `MSG_SetGroupQuest`
- `MSG_SetHouseTeleporter`
- `MSG_SetHousingGameState`
- `MSG_SetInstanceFish`
- `MSG_SetPlanningPhaseTimer`
- `MSG_SetPlatformFriends`
- `MSG_SetPlatformIgnore`
- `MSG_SetRentalTimer`
- `MSG_SetResumeInstance`
- `MSG_SetST`
- `MSG_SetST2`
- `MSG_SetSigilSlot`
- `MSG_SetStatus`
- `MSG_SetTestRealmWatermark`
- `MSG_SetVolunteerFlag`
- `MSG_SharedBankDeleteReagentOrPetSnackConfirm`
- `MSG_ShopBuyConfirm`
- `MSG_ShopList`
- `MSG_ShopLoyaltyList`
- `MSG_ShopSellConfirm`
- `MSG_ShowClientGroupElixirPopup`
- `MSG_ShowClientMessageBox`
- `MSG_ShowCombatUI`
- `MSG_ShowFishingCast`
- `MSG_ShowGUI`
- `MSG_ShowPetCard`
- `MSG_ShowcasedStoreItemInfo`
- `MSG_SocialControl`
- `MSG_SocialKioskRequest`
- `MSG_SpellList`
- `MSG_SpellTrainComplete`
- `MSG_SplashEnabled`
- `MSG_StartCharacterList`
- `MSG_StartHousingGame`
- `MSG_StartRide`
- `MSG_StartStagedCinematic`
- `MSG_StartTrain`
- `MSG_StitchItemsConfirm`
- `MSG_StitchMountsConfirm`
- `MSG_StopInteractiveMusicLoop`
- `MSG_StorageClientAdd`
- `MSG_StorageClientRemove`
- `MSG_SubmitCombatSigils`
- `MSG_SubscriberOnlyItems`
- `MSG_SwitchGotoCommons`
- `MSG_SwitchToPet`
- `MSG_TEAMUPREMOVEPLAYER`
- `MSG_TIEREDSPELLDOPREPFORMP`
- `MSG_TIEREDSPELLREFUND`
- `MSG_TIEREDSPELLREFUNDFORMP`
- `MSG_TIEREDSPELLUPGRADE`
- `MSG_TOURNAMENTLOOTROLLINFO`
- `MSG_TOURNAMENTLOOTROLLRESPONSE`
- `MSG_TRADE_ITEM`
- `MSG_TRADE_MONEY`
- `MSG_TeamUpAddPlayerToClient`
- `MSG_TeamUpFailed`
- `MSG_TeamUpRemovePlayerFromClient`
- `MSG_TeamUpTeleportPlayer`
- `MSG_TeleportedToDeletedLot`
- `MSG_TieredSpellDoPrepForMPResp`
- `MSG_TieredSpellDoPrepForMPResponse`
- `MSG_TieredSpellRefundForMPResp`
- `MSG_TieredSpellRefundForMPResponse`
- `MSG_TieredSpellRefundResponse`
- `MSG_TieredSpellUpgradeResp`
- `MSG_TieredSpellUpgradeResponse`
- `MSG_TimedAccessPasses`
- `MSG_TournamentLootRollInfo`
- `MSG_TournamentLootRollResult`
- `MSG_TournamentUpdate`
- `MSG_TradeChangeItem`
- `MSG_TradeChangeMoney`
- `MSG_TradeJoinRequest`
- `MSG_TradeJoinStatus`
- `MSG_TradeReadyStatus`
- `MSG_TradeRequest`
- `MSG_TradeResult`
- `MSG_TransferCharResponse`
- `MSG_TransferChar_Rsp`
- `MSG_Transfer_Instance`
- `MSG_Transfer_Realms`
- `MSG_TreasureBuyConfirm`
- `MSG_TreasureShopList`
- `MSG_TutorialEvent`
- `MSG_Tutorials`
- `MSG_UNLOCKPETTALENT`
- `MSG_UNLOCKSOCKETS`
- `MSG_UNLOCKTRIGGERDATA`
- `MSG_UNSOCKETJEWELREQUEST`
- `MSG_UPDATEAFTERCOMBATDANCE`
- `MSG_UPDATECLIENTPLATFORM`
- `MSG_UPDATEDISABLECROSSPLAY`
- `MSG_UPDATEITEMSPELLEXCLUSIONLIST`
- `MSG_UPDATEREALLOWENDORSEMENT`
- `MSG_UPDATEREMEMBERLASTREALM`
- `MSG_UPDATESHOWPVPOPTION`
- `MSG_UPDATETEAMUPREADY`
- `MSG_UPDATETELEPORTEFFECT`
- `MSG_UPDATETUTORIALTIPLOG`
- `MSG_USEPETADVENTUREPOWER`
- `MSG_UnequipSocketedJewel`
- `MSG_UnlockPetTalent`
- `MSG_UnlockSocketsConfirm`
- `MSG_UnlockTriggerData`
- `MSG_UnstitchOpen`
- `MSG_UpdateAdventurePowerCooldown`
- `MSG_UpdateAfterCombatDance`
- `MSG_UpdateArchmastery`
- `MSG_UpdateArenaPoints`
- `MSG_UpdateAtticCount`
- `MSG_UpdateBankLimit`
- `MSG_UpdateCantripXP`
- `MSG_UpdateClassProjectButton`
- `MSG_UpdateClassProjectPlayerProgress`
- `MSG_UpdateClassProjectStatus`
- `MSG_UpdateCollectedEssences`
- `MSG_UpdateCombatParticipant`
- `MSG_UpdateCustomEmotes`
- `MSG_UpdateDuelTimer`
- `MSG_UpdateEquipmentSets`
- `MSG_UpdateEventCurrency1`
- `MSG_UpdateEventCurrency2`
- `MSG_UpdateExtraInventory`
- `MSG_UpdateFishingXP`
- `MSG_UpdateFriendlyWorld`
- `MSG_UpdateGardeningXP`
- `MSG_UpdateGender`
- `MSG_UpdateGoal`
- `MSG_UpdateGold`
- `MSG_UpdateGuildName`
- `MSG_UpdateGuildUnlockTrigger`
- `MSG_UpdateHealth`
- `MSG_UpdateHousingPet`
- `MSG_UpdateIslandSpace`
- `MSG_UpdateItemSpellExclusionList`
- `MSG_UpdateLoyaltyPurchase`
- `MSG_UpdateMana`
- `MSG_UpdateMaximumHousingItems`
- `MSG_UpdateMonsterMagicXP`
- `MSG_UpdateMuseumExhibit`
- `MSG_UpdateOverflowXP`
- `MSG_UpdatePetBillboard`
- `MSG_UpdatePhotoFilters`
- `MSG_UpdatePipConversion`
- `MSG_UpdatePotions`
- `MSG_UpdatePowerPip`
- `MSG_UpdatePurchasedCharacterSlots`
- `MSG_UpdatePvPCurrency`
- `MSG_UpdatePvPTourneyCurrency`
- `MSG_UpdateQuantity`
- `MSG_UpdateResumeInstanceTime2`
- `MSG_UpdateRitualObject`
- `MSG_UpdateSchool`
- `MSG_UpdateShadowPipRating`
- `MSG_UpdateSubscriberBenefitFlags`
- `MSG_UpdateTSDonePrepForMP`
- `MSG_UpdateTSDonePrepforMP`
- `MSG_UpdateTSMarkedAsUntrained`
- `MSG_UpdateTeamUpReady`
- `MSG_UpdateTeleportEffect`
- `MSG_UpdateTrain`
- `MSG_UpdateTraining`
- `MSG_UpdateTutorialTipLog`
- `MSG_UpdateXP`
- `MSG_UpdateZoneCounter`
- `MSG_UpdateZoneTimer`
- `MSG_UseFriendFinderCodeResponse`
- `MSG_UseRecipe`
- `MSG_UserAdmitInd`
- `MSG_UserAuthenRsp`
- `MSG_UserValidateRsp`
- `MSG_VISITGUILDHOUSE`
- `MSG_Visibility`
- `MSG_VisitGuildHouse`
- `MSG_VolunteerRequest`
- `MSG_WHIRLYBURLYMESSAGE`
- `MSG_WebCharacterInfo`
- `MSG_WhirlyBurlyMessage`
- `MSG_WhirlyBurlyOpenKiosk`
- `MSG_WizBang`
- `MSG_WizGameStats`
- `MSG_WorldTeleportList`
- `MSG_ZONEHOP`
- `MSG_Zombie_Player`
- `MSG_ZoneClusterInfo`
- `MSG_ZoneEventTimerExpired`
- `MSG_ZoneGateList`
- `MSG_ZoneTransfer`
- `MSG_ZoneTransferRequest`
