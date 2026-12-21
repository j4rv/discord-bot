package main

import (
	"errors"
	"time"
)

var dbFilename = "db.sqlite"

var errNotFound = errors.New("not found")

var zero = 0.0
var strongboxMinAmount = 1.0
var strongboxMaxAmount = 1000.0
var warnMessageMinLength = 1
var warnMessageMaxLength = 320
var discordMessageMaxLength = 1900
var commandKeyMaxLength = 32
var maxServerUserMods = 15

const discordMaxMessageLength = 2000
const avatarTargetSize = "1024"
const maxInputImagePixels = 2_000_000
const maxInputImageSizeBytes = 20 * 1024 * 1024

const cleanStateMessagesCRON = "0 * * * *"
const stateMessageMaxLifetime = 2 * 24 * time.Hour
const maxMessageCount = 100
const expensiveOperationCooldown = 15 * time.Second
const commandCooldown = time.Minute * 5

// https://discord.com/branding
const colorBlue = 0x5865F2
const colorYellow = 0xFEE75C
const colorRed = 0xD22D39
const colorGreen = 0x008545
const colorBlack = 0x242428

const serverPropListSeparator = ";"
const serverPropCustomTimeoutRoleName = "custom_timeout_role_name"
const serverPropErrorsHere = "errors_here"
const serverPropAnnounceHere = "announce_here"
const serverPropMessageLogs = "message_logs"
const serverPropFixBadEmbedLinks = "fix_twitter_links"
const serverPropMaxSimpleCommands = "max_simple_commands"
const serverPropShadowFeatureMassShootings = "mass_shootings_enabled"
const serverPropShadowFeatureTimeoutRealm = "realm_timeouts_instead"
const serverPropShadowFeatureTriviaRealm = "trivia_wrong_realms"
const serverPropShadowFeatureKickLongRealms = "kick_long_realms"
const timeoutDurationMinimumForKick = 7 * 24 * time.Hour
const serverPropUwuJailedUser = "uwu_jailed_user"
const serverPropYes = "Y"
const serverPropNo = "N"
const serverPropMods = "mod_user_ids"

const eventCommandCoded = "command-coded"
const eventCommandSimple = "command-simple"
const eventCommandRandom = "command-random"
const eventCommandSlash = "command-slash"
const eventShoot = "shoot"
const eventShootAll = "shoot-all"
const eventNuke = "nuke"
const eventMineExplosion = "mine"
const eventTrivia = "trivia"
const event8Ball = "8ball"
const eventUwu = "uwu"
const eventLinkFixed = "link-fixed"

const defaultTimeoutRoleName = "Shadow Realm"
const shootCritChance = 0.05
const shootMisfireChance = 0.2
const shootEveryoneEvacuationSuccessfulChance = 0.25
const timeoutDurationWhenShot = 4 * time.Minute
const timeoutDurationWhenCritShot = 15 * time.Minute
const timeoutDurationWhenMisfire = 8 * time.Minute
const timeoutDurationWhenNuclearCatastrophe = 2 * time.Minute
const timeoutDurationWhenShotEveryone = 4 * time.Minute
const timeoutDurationWhenEveryoneShooter = 7 * 24 * time.Hour
const timeoutDurationWhenTriviaWrong = 3 * time.Minute
const nuclearCatastropheChance = 0.006
const nuclearCatastropheRandomCommandChance = 0.001
const nuclearCatastropheMinDeaths = 5
const nuclearCatastropheMaxDeaths = 20
const nuclearCatastropheResponse = "https://c.tenor.com/fxSZIUDpQIMAAAAC/explosion-nichijou.gif"

const actionSchedulerInterval = 5 * time.Second
const actionSchedulerMaxBatch = 500
const actionReminderMaxPerUser = 10
const actionFixedMessageAuthorTTL = 7 * 24 * time.Hour
const actionTypeMessage = "MESSAGE"
const actionTypeReminder = "REMINDER"
const actionTypeRemoveRole = "REMOVE_ROLE"
const actionTypeFixedMessageAuthor = "FIX_MSG_AUTHOR"
const targetTypeUser = "USER"
const targetTypeChannel = "CHANNEL"
const targetTypeMessage = "MESSAGE"

const minesMaxSetsPerGuild = 10
const minesMaxAmount = 100
const minesMaxDurationSeconds = 24 * 60 * 60
const minesMaxCustomMessageLength = 200
const minesMinChance = 0.000001
const minesMaxChance = 1.0
const minesMinTriggerTextChance = 0.2
const minesMaxTriggerTextChance = 1.0
const minesMaxTriggerTextLength = 60
const minesNukeChance = 0.006
const minesNukeResponse = "https://tenor.com/e7oFJluWQlO.gif"

const interactionDataOriginalMessageId = 1
const interactionDataZzzScrapsObj = 100
const interactionDataZzzRoomIndex = 101
const buttonCustomIdSeparator = ";"

const backupCRON = "0 0 * * 1"
const dailyCheckInReminderCRON = "CRON_TZ=Asia/Shanghai 0 0 * * *"
const dailyCheckInReminderMessage = `Remember to do the Daily Check-In!
- [Genshin Impact](https://webstatic-sea.mihoyo.com/ys/event/signin-sea/index.html?act_id=e202102251931481)
- [Honkai: Star Rail](https://act.hoyolab.com/bbs/event/signin/hkrpg/index.html?act_id=e202303301540311)
- [Zenless Zone Zero](https://act.hoyolab.com/bbs/event/signin/zzz/e202406031448091.html?act_id=e202406031448091)
- [Petit Planet](https://act.hoyolab.com/planet/mx-community/signin/index.html?#/pages/index?act_id=e202611201450041&biz=planet)
Use !mihoyodailycheckinstop if you want to stop these reminders.`
const parametricReminderCRON = "0 * * * *"
const parametricReminderMessage = "Remember to use the Parametric Transformer!\nI will remind you again in 7 days.\nUse !parametrictransformerstop if you want to stop these reminders."
const playStoreReminderCRON = "0 * * * *"
const playStoreReminderMessage = "Remember to get the weekly Play Store prize!\nI will remind you again in 7 days.\nUse !playstorestop if you want to stop these reminders."
const react4RolesCRON = "0 0 * * 6"

// Messages
const userMustBeAdminMessage = "Only the bot's admin can do that"
const userMustBeModMessage = "Only a mod can do that"
const notAGuildMessage = "This command can only be used on a server"
const commandReceivedMessage = "Gotcha!"
const commandSuccessMessage = "Successfully donette!"
const commandWithTwoArgumentsError = "Something went wrong, please make sure to use the command with the following format: '!command (...) (...)'"
const commandWithMentionError = "Something went wrong, please make sure that the command has a user mention"
const expensiveOperationErrorMsg = "You just executed an expensive operation, please wait a bit u_u"
