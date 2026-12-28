package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"regexp"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
	"github.com/j4rv/discord-bot/pkg/eightball"
	"github.com/j4rv/discord-bot/pkg/ppgen"
)

const roleEveryone = "@everyone"
const globalGuildID = ""

var commandPrefixOptionalAsteriskRegex = regexp.MustCompile(`^!\w*\*?\s*`)
var commandPrefixRegex = regexp.MustCompile(`^!\w+\s*`)
var commandWithTwoArguments = regexp.MustCompile(`^!\w+\s*(\(.{1,36}\))\s*(\(.{1,36}\))`)
var commandWithMention = regexp.MustCompile(`^!\w+\s*<@!?(\d+)>`)

const twitterURLPattern = `https?://(?:www\.)?(?:twitter|x)\.com/\S+`

var twitterURLRegex = regexp.MustCompile(`^` + twitterURLPattern)
var supportedDomainsRegex = regexp.MustCompile(
	`\b` + twitterURLPattern +
		`|\bhttps?:\/\/(?:www\.)?pixiv\.net\/\S+` +
		`|\bhttps?:\/\/(?:(?:www\.|music\.)?youtube\.com|youtu\.be)\/\S+` +
		`|\bhttps?:\/\/(?:www\.)?bilibili\.com\/\S+` +
		`|\bhttps?:\/\/(?:open\.)?spotify\.com\/\S+`,
)

type command func(*discordgo.Session, *discordgo.MessageCreate, context.Context) bool

type paginatedQueryInput struct {
	Page  int    `short:"p" long:"page" default:"1" description:"Page index, starting at 1."`
	Query string `short:"q" long:"query" description:"Only show commands that contain this text in its name."`
}

func onMessageCreated(ctx context.Context) func(ds *discordgo.Session, mc *discordgo.MessageCreate) {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("panic in onMessageCreated: %s\n%s", r, string(debug.Stack()))
			}
		}()

		if mc == nil || mc.Author == nil || mc.Author.Bot || len(mc.Content) == 0 {
			return
		}

		go newMessageMineCheck(ds, mc)

		// Process commands
		if mc.Content[0] == '!' {
			if processCommand(ds, mc, ctx) {
				return
			}
		}

		// Process Bot mentions
		if strings.Contains(mc.Content, ds.State.User.Mention()) || strings.Contains(mc.Content, "@jrok") {
			processBotMention(ds, mc, ctx)
		}

		if newMessageUwuCheck(ds, mc) {
			// if a message get uwufied, dont continue (to prevent double msgs in some cases)
			return
		}

		// Twitter links replacement
		if supportedDomainsRegex.MatchString(mc.Content) {
			processMessageWithBadEmbedLinks(ds, mc, ctx)
			return
		}
	}
}

// the command key must be lowercased
var commands = map[string]command{
	// public
	"!version":                   simpleTextResponse("v3.10.5"),
	"!source":                    simpleTextResponse("Source code: https://github.com/j4rv/discord-bot"),
	"!mihoyodailycheckin":        answerGenshinDailyCheckIn,
	"!mihoyodailycheckinstop":    answerGenshinDailyCheckInStop,
	"!genshindailycheckin":       answerGenshinDailyCheckIn,
	"!genshindailycheckinstop":   answerGenshinDailyCheckInStop,
	"!parametrictransformer":     answerParametricTransformer,
	"!parametrictransformerstop": answerParametricTransformerStop,
	"!playstore":                 answerPlayStore,
	"!playstorestop":             answerPlayStoreStop,
	"!randomartifact":            notSpammable(answerRandomArtifact),
	"!randomartifactset":         notSpammable(answerRandomArtifactSet),
	"!randomdomainrun":           notSpammable(answerRandomDomainRun),
	"!remindme":                  notSpammable(answerRemindme),
	"!remindmein":                notSpammable(answerRemindme),
	"!roll":                      notSpammable(answerRoll),
	"!shoot":                     notSpammable(answerShoot),
	"!pp":                        notSpammable(answerPP),
	"!minesweeper":               notSpammable(answerMinesweeper),
	"!minesweepercredits":        notSpammable(simpleTextResponse("Credits to @heathcliff26: https://github.com/heathcliff26/go-minesweeper")),
	"!listcommands":              notSpammable(answerListCommands),
	"!listglobalcommands":        notSpammable(answerListGlobalCommands),
	"!findcommand":               notSpammable(answerFindCommand),
	"!listservercommands":        guildOnly(notSpammable(answerListGuildCommands)),
	// hidden or easter eggs
	"!hello":        notSpammable(answerHello),
	"!liquid":       notSpammable(answerLiquid),
	"!don":          notSpammable(answerDon),
	"!sniper_shoot": notSpammable(answerSniperShoot),
	// only available for discord mods
	"!addmod":               guildOnly(modOnly(answerAddMod)),
	"!removemod":            guildOnly(modOnly(answerRemoveMod)),
	"!checkmods":            guildOnly(modOnly(answerCheckMods)),
	"!roleids":              guildOnly(modOnly(answerRoleIDs)),
	"!react4roles":          guildOnly(modOnly(answerMakeReact4RolesMsg)),
	"!addcommand":           guildOnly(modOnly(answerAddCommand)),
	"!replacecommand":       guildOnly(modOnly(answerReplaceCommand)),
	"!removecommand":        guildOnly(modOnly(answerRemoveCommand)),
	"!deletecommand":        guildOnly(modOnly(answerRemoveCommand)),
	"!commandcreator":       guildOnly(modOnly(answerCommandCreator)),
	"!allowspamming":        guildOnly(modOnly(answerAllowSpamming)),
	"!preventspamming":      guildOnly(modOnly(answerPreventSpamming)),
	"!setcustomtimeoutrole": guildOnly(modOnly(answerSetCustomTimeoutRole)),
	"!errorshere":           guildOnly(modOnly(answerErrorsHere)),
	"!testerror":            guildOnly(modOnly(answerTestError)),
	"!announcehere":         guildOnly(modOnly(answerAnnounceHere)),
	"!fixbadembedlinks":     guildOnly(modOnly(answerFixBadEmbedLinks)),
	"!messagelogs":          guildOnly(modOnly(answerMessageLogs)),
	"!commandstats":         guildOnly(modOnly(answerCommandStats)),
	"!placemines":           guildOnly(modOnly(answerPlaceMines)),
	"!checkmines":           guildOnly(modOnly(answerCheckMines)),
	"!removemines":          guildOnly(modOnly(answerRemoveMines)),
	"!removeservermines":    guildOnly(modOnly(answerRemoveGuildMines)),
	"!togglemassshootings":  guildOnly(modOnly(toggleShadowFeature(serverPropShadowFeatureMassShootings, "Mass Shootings"))),
	"!toggletriviarealm":    guildOnly(modOnly(toggleShadowFeature(serverPropShadowFeatureTriviaRealm, "Answering Trivia wrong Shadow Realms"))),
	"!toggletimeoutrealm":   guildOnly(modOnly(toggleShadowFeature(serverPropShadowFeatureTimeoutRealm, "Users get timed out instead of Shadow Realmed"))),
	"!togglekickrealm":      guildOnly(modOnly(toggleShadowFeature(serverPropShadowFeatureKickLongRealms, "Users get kicked instead whenever they would get Realmed for over "+humanDurationString(timeoutDurationMinimumForKick)))),
	"!uwujail":              guildOnly(modOnly(answerUwuJail)),
	"!uwurelease":           guildOnly(modOnly(answerUwuRelease)),
	// only available for the bot owner
	//"!dbadminselect":       adminOnly(answerAdminDb(dbAdmin.ExecuteSelect)),
	//"!dbadminexec":         adminOnly(answerAdminDb(dbAdmin.ExecuteExec)),
	"!setserverprop":       adminOnly(answerSetServerProperty),
	"!nuketest":            guildOnly(adminOnly(answerForceNuke)),
	"!guildlist":           adminOnly(answerGuildList),
	"!addglobalcommand":    adminOnly(answerAddGlobalCommand),
	"!removeglobalcommand": adminOnly(answerRemoveGlobalCommand),
	"!deleteglobalcommand": adminOnly(answerRemoveGlobalCommand),
	"!announce":            adminOnly(answerAnnounce),
	"!dbbackup":            adminOnly(answerDbBackup),
	"!runtimestats":        adminOnly(answerRuntimeStats),
	"!sudoplacemines":      adminOnly(answerPlaceMines),
	"!sudocheckmines":      adminOnly(answerCheckMines),
	"!abort":               adminOnly(answerAbort),
	"!reboot":              adminOnly(answerReboot),
	"!shutdown":            adminOnly(answerShutdown),
	"!abortshutdown":       adminOnly(answerAbortShutdown),
}

func processCommand(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) (handled bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("panic in processCommand: %v\n%s", r, debug.Stack())
			handled = true
		}
	}()

	commandKey := strings.TrimSpace(commandPrefixOptionalAsteriskRegex.FindString(mc.Content))
	lowercaseCommandKey := strings.ToLower(commandKey)
	command, ok := commands[lowercaseCommandKey]

	if ok {
		if command(ds, mc, ctx) {
			sendEvent(eventCommandCoded, userString(mc.Author))
			onSuccessCommandCall(mc, lowercaseCommandKey)
			log.Printf("[%s] [%s] %s", mc.ChannelID, mc.Author.Username, commandKey)
		}
		return true
	}

	if isRandomCommand(commandKey) {
		sendEvent(eventCommandRandom, userString(mc.Author))
		if rand.Float32() <= nuclearCatastropheRandomCommandChance {
			answerForceNuke(ds, mc, ctx)
			return true
		}
		var err error
		commandKey, err = commandDS.pickRandomCommand(commandKey, mc.GuildID)
		if err != nil {
			return true
		}
	}
	commandKey = strings.ToLower(commandKey)

	response, err := commandDS.simpleCommandResponse(commandKey, mc.GuildID)
	if err != nil {
		adminNotifyIfErr("simpleCommandResponse", err, ds)
		return false
	}

	if notSpammable(simpleTextResponse(response))(ds, mc, ctx) {
		sendEvent(eventCommandSimple, userString(mc.Author))
		onSuccessCommandCall(mc, commandKey)
		log.Printf("[%s] [%s] %s", mc.ChannelID, mc.Author.Username, commandKey)
		return true
	}

	return false
}

func processBotMention(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) {
	if !strings.Contains(mc.Content, "?") {
		return
	}

	replacer := strings.NewReplacer(
		"@jrok", "",
		fmt.Sprintf("<@%s>", ds.State.User.ID), "",
		fmt.Sprintf("<@!%s>", ds.State.User.ID), "",
	)
	question := strings.TrimSpace(replacer.Replace(mc.Content))

	sendEvent(event8Ball, userString(mc.Author))
	ds.ChannelMessageSend(mc.ChannelID, eightball.Response(question))
}

// Checks if the message has the format !asdasd*. The "!" should have been checked previously
func isRandomCommand(fullCommand string) bool {
	r, _ := utf8.DecodeLastRuneInString(fullCommand)
	if r != '*' {
		return false
	}
	return len(strings.Fields(fullCommand)) == 1
}

func onSuccessCommandCall(mc *discordgo.MessageCreate, commandKey string) {
	if mc.GuildID != globalGuildID {
		commandDS.increaseCommandCountStat(mc.GuildID, commandKey)
	}
	channelIsSpammable, _ := commandDS.isChannelSpammable(mc.ChannelID)
	if !channelIsSpammable {
		resetUserCooldown(mc.Author.ID)
	}
}

// Command Answers

func simpleTextResponse(body string) func(*discordgo.Session, *discordgo.MessageCreate, context.Context) bool {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		_, err := ds.ChannelMessageSend(mc.ChannelID, body)
		return err == nil
	}
}

func toggleShadowFeature(propertyKey, featureName string) func(*discordgo.Session, *discordgo.MessageCreate, context.Context) bool {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		current, err := serverDS.getServerProperty(mc.GuildID, propertyKey)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			serverNotifyIfErr("toggleShadowFeature: get "+propertyKey, err, mc.GuildID, ds)
			return false
		}

		newValue := serverPropYes
		enabled := true
		if err == nil && current == serverPropYes {
			newValue = serverPropNo
			enabled = false
		}

		err = serverDS.setServerProperty(mc.GuildID, propertyKey, newValue)
		serverNotifyIfErr("toggleShadowFeature: set "+propertyKey, err, mc.GuildID, ds)
		if err != nil {
			return false
		}

		if enabled {
			ds.ChannelMessageSend(mc.ChannelID, fmt.Sprintf("%s: enabled.", featureName))
		} else {
			ds.ChannelMessageSend(mc.ChannelID, fmt.Sprintf("%s: disabled.", featureName))
		}

		return true
	}
}

func answerHello(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	var err error
	if mc.Author.ID == adminID {
		_, err = ds.ChannelMessageSend(mc.ChannelID, "Hewwo master uwu")
	} else {
		_, err = ds.ChannelMessageSend(mc.ChannelID, "Hello!")
	}
	return err == nil
}

func answerPP(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	seed, err := strconv.ParseInt(mc.Author.ID, 10, 64)
	serverNotifyIfErr("answerPP: parsing user id: "+mc.Author.ID, err, mc.GuildID, ds)
	if err != nil {
		return false
	}
	seed *= unixDay()
	pp := ppgen.NewPenisWithSeed(seed)
	_, err = ds.ChannelMessageSend(mc.ChannelID, fmt.Sprintf("%s's penis: %s", mc.Author.Mention(), pp))
	return err == nil
}

func answerRemindme(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	currentReminders, _ := schedulerDS.getScheduledActionsByTargetIDAndActionType(mc.Author.ID, actionTypeReminder)
	if len(currentReminders) >= actionReminderMaxPerUser {
		sendDirectMessage(mc.Author.ID, "Please don't abuse the reminder system! :<", ds)
		return false
	}

	timeToWait, reminderBody := processTimedCommand(mc.Content)
	if timeToWait == 0 {
		ds.ChannelMessageSend(mc.ChannelID, "Please provide a time. For example: 365d, or 4h, or 8h 35m...")
		return false
	}

	if strings.TrimSpace(reminderBody) == "" {
		reminderBody = "Reminder to do... something!"
	}

	_, err := sendDirectMessage(mc.Author.ID, fmt.Sprintf("Gotcha! will remind you in `%s` with the message ```\n%s```", humanDurationString(timeToWait), reminderBody), ds)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "I can't DM you u_u")
		return false
	}

	ds.MessageReactionAdd(mc.ChannelID, mc.ID, "✅")
	err = schedulerDS.addScheduledActionAfterDuration(timeToWait, mc.Author.ID, targetTypeUser, actionTypeReminder, reminderBody)
	return err == nil
}

func answerRoll(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
	diceSides, err := strconv.Atoi(commandBody)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "This command needs a numeric argument")
		return false
	}
	if diceSides <= 0 {
		ds.ChannelMessageSend(mc.ChannelID, "Dice sides amount must be positive!")
		return false
	}
	result := rand.Intn(diceSides) + 1
	ds.ChannelMessageSend(mc.ChannelID, fmt.Sprintf("You rolled a %d!", result))
	return true
}

func answerAllowSpamming(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := commandDS.addSpammableChannel(mc.ChannelID)
	serverNotifyIfErr("addSpammableChannel", err, mc.GuildID, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, commandReceivedMessage)
	}
	return err == nil
}

func answerPreventSpamming(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := commandDS.removeSpammableChannel(mc.ChannelID)
	serverNotifyIfErr("removeSpammableChannel", err, mc.GuildID, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, commandReceivedMessage)
	}
	serverNotifyIfErr("MessageReactionAdd", err, mc.GuildID, ds)
	return err == nil
}

func answerSetCustomTimeoutRole(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	guildID := mc.GuildID

	timeoutRoleName := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
	_, err := guildRoleByName(ds, guildID, timeoutRoleName)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, fmt.Sprintf("Could not find role '%s'", timeoutRoleName))
		return false
	}

	err = setCustomTimeoutRole(ds, guildID, timeoutRoleName)
	serverNotifyIfErr("setCustomTimeoutRole", err, mc.GuildID, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, fmt.Sprintf("Custom timeout role set to '%s'", timeoutRoleName))
	}
	return err == nil
}

func answerAnnounceHere(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := serverDS.setServerProperty(mc.GuildID, serverPropAnnounceHere, mc.ChannelID)
	serverNotifyIfErr("answerAnnounceHere", err, mc.GuildID, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, "Okay! Will send announcements in this channel")
	}
	return err == nil
}

func answerErrorsHere(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := serverDS.setServerProperty(mc.GuildID, serverPropErrorsHere, mc.ChannelID)
	serverNotifyIfErr("answerErrorsHere", err, mc.GuildID, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, "Okay! Will send the errors in this channel")
	}
	return err == nil
}

func answerTestError(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	serverNotifyIfErr("Test", errors.New("this is a test"), mc.GuildID, ds)
	return true
}

func answerFixBadEmbedLinks(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	currSetting, _ := serverDS.getServerProperty(mc.GuildID, serverPropFixBadEmbedLinks)
	newSetting := serverPropYes
	if currSetting == serverPropYes {
		newSetting = serverPropNo
	}
	err := serverDS.setServerProperty(mc.GuildID, serverPropFixBadEmbedLinks, newSetting)
	if err == nil && newSetting == serverPropYes {
		ds.ChannelMessageSend(mc.ChannelID, "Okay! Will fix bad embed links")
	} else if err == nil && newSetting == serverPropNo {
		ds.ChannelMessageSend(mc.ChannelID, "Okay! Will not fix bad embed links")
	}
	return err == nil
}

func processMessageWithBadEmbedLinks(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) {
	currSetting, _ := serverDS.getServerProperty(mc.GuildID, serverPropFixBadEmbedLinks)
	if currSetting != serverPropYes {
		return
	}

	if links, hasTwitter, hasOther := twitterLinks(mc.Content); hasTwitter {
		if len(links) == 0 || mc.Flags&discordgo.MessageFlagsSuppressEmbeds != 0 {
			return
		}
		reply, err := ds.ChannelMessageSendComplex(mc.ChannelID, &discordgo.MessageSend{
			Content:         strings.Join(links, "\n"),
			Reference:       mc.Message.Reference(),
			AllowedMentions: &discordgo.MessageAllowedMentions{},
		})
		if err != nil {
			serverNotifyIfErr("processMessageWithBadEmbedLinks::reply", err, mc.GuildID, ds)
			return
		}
		rememberMessageWithBadEmbedAuthor(ds, mc, reply)
		sendEvent(eventLinkFixed, userString(mc.Author))

		// Discord can only suppress all embeds on a message, including unrelated ones.
		if !hasOther {
			edit := discordgo.NewMessageEdit(mc.ChannelID, mc.ID)
			edit.Flags = mc.Flags | discordgo.MessageFlagsSuppressEmbeds
			_, err = ds.ChannelMessageEditComplex(edit)
			serverNotifyIfErr("processMessageWithBadEmbedLinks::suppress", err, mc.GuildID, ds)
		}
		return
	}

	cleanedContent := cleanMessageContent(mc.Content)
	if mc.Content == cleanedContent {
		return
	}

	sendEvent(eventLinkFixed, userString(mc.Author))

	fixedMsg, err := sendAsUser(ds, mc.Author, mc.ChannelID, cleanedContent, mc.ReferencedMessage)
	if err != nil {
		serverNotifyIfErr("processMessageWithBadEmbedLinks::sendAsUser", err, mc.GuildID, ds)
		return
	}
	rememberMessageWithBadEmbedAuthor(ds, mc, fixedMsg)

	ds.State.MessageRemove(mc.Message)
	err = ds.ChannelMessageDelete(mc.ChannelID, mc.ID)
	if err != nil {
		serverNotifyIfErr("processMessageWithBadEmbedLinks::ds.ChannelMessageDelete", err, mc.GuildID, ds)
		return
	}
}

func rememberMessageWithBadEmbedAuthor(ds *discordgo.Session, mc *discordgo.MessageCreate, new *discordgo.Message) {
	if mc == nil || new == nil {
		adminNotifyIfErr("rememberMessageWithBadEmbedAuthor", errors.New("nil arguments"), ds)
		return
	}
	deletionTime := time.Now().Add(actionFixedMessageAuthorTTL)
	err := schedulerDS.addScheduledAction(deletionTime, new.ID, targetTypeMessage, actionTypeFixedMessageAuthor, mc.Author.ID)
	serverNotifyIfErr("rememberMessageWithBadEmbedAuthor", err, mc.GuildID, ds)
}

func answerDeleteLinkFixMessage(ds *discordgo.Session, ic *discordgo.InteractionCreate) {
	interactionUserId := interactionUser(ic).ID
	messageId := ic.ApplicationCommandData().TargetID
	scheduledActionId := -1

	if !isAdmin(interactionUserId) {
		// Find the original author
		authorData, err := schedulerDS.getScheduledActionsByTargetIDAndActionType(messageId, actionTypeFixedMessageAuthor)
		if err != nil || len(authorData) == 0 {
			ds.InteractionRespond(ic.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Content: "Could not find original author, only a mod can delete that message",
					Flags:   discordgo.MessageFlagsEphemeral,
				},
			})
			return
		}
		author := authorData[0].ActionData
		scheduledActionId = authorData[0].ID

		// Check if the user is the author
		if interactionUserId != author {
			ds.InteractionRespond(ic.Interaction, &discordgo.InteractionResponse{
				Type: discordgo.InteractionResponseChannelMessageWithSource,
				Data: &discordgo.InteractionResponseData{
					Content: "You did not send that message!!!",
					Flags:   discordgo.MessageFlagsEphemeral,
				},
			})
			return
		}
	}

	// Try to delete and respond if it was successful
	err := ds.ChannelMessageDelete(ic.ChannelID, messageId)
	serverNotifyIfErr("answerDeleteLinkFixMessage::ChannelMessageDelete", err, ic.GuildID, ds)
	if err != nil {
		ds.InteractionRespond(ic.Interaction, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Content: "Sorry, I could not delete the message u_u",
				Flags:   discordgo.MessageFlagsEphemeral,
			},
		})
		return
	}
	ds.InteractionRespond(ic.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Content: "Message deleted ^w^",
			Flags:   discordgo.MessageFlagsEphemeral,
		},
	})
	schedulerDS.removeScheduledAction(scheduledActionId)
}

func answerMessageLogs(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := serverDS.setServerProperty(mc.GuildID, serverPropMessageLogs, mc.ChannelID)
	serverNotifyIfErr("answerMessageLogs", err, mc.GuildID, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, "Okay! Will send message logs in this channel")
	}
	return err == nil
}

func answerCommandStats(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	var input paginatedQueryInput
	if err := parseCommandArgs(&input, mc.Content); err != nil {
		ds.ChannelMessageSend(mc.ChannelID, err.Error())
		return false
	}

	stats, err := commandDS.paginatedGuildCommandStats(mc.GuildID, input.Page, 20, input.Query)
	if err != nil {
		serverNotifyIfErr("answerCommandStats: get command stats", err, mc.GuildID, ds)
		return false
	}

	statsMsg := ""
	for _, s := range stats {
		statsMsg += fmt.Sprintf("%s: %d\n", s.Command, s.Count)
	}
	_, err = ds.ChannelMessageSendEmbed(mc.ChannelID, &discordgo.MessageEmbed{
		Title:       "Command stats - Page " + strconv.Itoa(input.Page),
		Description: "```" + statsMsg + "```",
	})
	return err == nil
}

func answerGuildList(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	var allGuilds []*discordgo.UserGuild
	var afterID string

	for {
		guilds, err := ds.UserGuilds(100, afterID, "", true)
		if err != nil {
			adminNotifyIfErr("answerGuildList", err, ds)
			return false
		}

		if len(guilds) == 0 {
			break
		}

		allGuilds = append(allGuilds, guilds...)

		if len(guilds) < 100 {
			break
		}

		afterID = guilds[len(guilds)-1].ID
	}

	var guildsMsg strings.Builder
	guildsMsg.WriteString(fmt.Sprintf("Found %d guilds:\n\n", len(allGuilds)))
	for _, g := range allGuilds {
		guildsMsg.WriteString(fmt.Sprintf(`%s
 - ID %s
 - Member count %d
 - Presence count %d

`, g.Name, g.ID, g.ApproximateMemberCount, g.ApproximatePresenceCount))
	}

	fileMessageSend(ds, mc.ChannelID, "Guilds", "guilds.md", guildsMsg.String())

	return true
}

// ---------- Simple command stuff ----------

func validateAndAddCommand(key, response, guildID, creatorUserID string) error {
	if key == "" {
		return errors.New("Command keys can't be empty")
	}
	if len(key) > commandKeyMaxLength {
		return errors.New("That command key is too long! :<")
	}
	if response == "" {
		return errors.New("Command responses can't be empty u_u")
	}

	return commandDS.addSimpleCommand(key, response, guildID, creatorUserID)
}

func answerAddCommand(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := commandPrefixRegex.ReplaceAllString(mc.Content, "")
	key := strings.TrimSpace(commandPrefixRegex.FindString(commandBody))
	response := commandPrefixRegex.ReplaceAllString(commandBody, "")

	err := validateAndAddCommand(key, response, mc.GuildID, mc.Author.ID)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "Could not create the command: "+err.Error())
		return false
	}

	ds.ChannelMessageSend(mc.ChannelID, commandSuccessMessage)
	return err == nil
}

func answerReplaceCommand(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := commandPrefixRegex.ReplaceAllString(mc.Content, "")
	key := strings.TrimSpace(commandPrefixRegex.FindString(commandBody))

	commandDS.removeSimpleCommand(key, mc.GuildID)
	return answerAddCommand(ds, mc, ctx)
}

func answerAddGlobalCommand(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := commandPrefixRegex.ReplaceAllString(mc.Content, "")
	key := strings.TrimSpace(commandPrefixRegex.FindString(commandBody))
	if key == "" {
		ds.ChannelMessageSend(mc.ChannelID, markdownDiffBlock("Could not get the key from the command body", "- "))
		return false
	}
	response := commandPrefixRegex.ReplaceAllString(commandBody, "")
	if response == "" {
		ds.ChannelMessageSend(mc.ChannelID, markdownDiffBlock("Could not get the response from the command body", "- "))
		return false
	}

	err := commandDS.addSimpleCommand(key, response, globalGuildID, mc.Author.ID)
	if err != nil {
		if err == errDuplicateCommand {
			ds.ChannelMessageSend(mc.ChannelID, "Could not create the command: "+err.Error())
		} else {
			ds.ChannelMessageSend(mc.ChannelID, "Could not create the command :(")
			adminNotifyIfErr("addCommand", err, ds)
		}
		return false
	}

	ds.ChannelMessageSend(mc.ChannelID, commandSuccessMessage)
	return err == nil
}

func answerRemoveCommand(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
	err := commandDS.removeSimpleCommand(commandBody, mc.GuildID)
	if err == errZeroRowsAffected {
		ds.ChannelMessageSend(mc.ChannelID, "I could not find that command! sowwy u_u")
		return false
	}
	serverNotifyIfErr("removeSimpleCommand", err, mc.GuildID, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, commandSuccessMessage)
	}
	return err == nil
}

func answerCommandCreator(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
	if commandBody == "" {
		return false
	}
	if commandBody[0] != '!' {
		commandBody = "!" + commandBody
	}

	creator, err := commandDS.getCommandCreator(commandBody, mc.GuildID)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "Could not find command creator. I'm sowwy u_u")
		return false
	}
	ds.ChannelMessageSendComplex(mc.ChannelID, &discordgo.MessageSend{
		Content:         fmt.Sprintf("Command creator: <@%s>", creator),
		AllowedMentions: &discordgo.MessageAllowedMentions{},
	})
	return true
}

func answerRemoveGlobalCommand(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
	err := commandDS.removeSimpleCommand(commandBody, globalGuildID)
	if err == errZeroRowsAffected {
		ds.ChannelMessageSend(mc.ChannelID, "I could not find that command! sowwy u_u")
	}
	adminNotifyIfErr("removeGlobalCommand", err, ds)
	if err == nil {
		ds.ChannelMessageSend(mc.ChannelID, commandSuccessMessage)
	}
	return err == nil
}

func answerFindCommand(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	ref := mc.ReferencedMessage
	if ref == nil {
		ds.ChannelMessageSend(mc.ChannelID, "Pls reference the command response you want to reverse search")
		return false
	}
	key, err := commandDS.getCommandKeyFromResponse(ref.Content, mc.GuildID)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "Could not find the command: "+err.Error())
		return false
	}
	ds.ChannelMessageSend(mc.ChannelID, key)
	return true
}

type adminDbExecuteFunc func(userID, query string) (string, error)

func answerAdminDb(
	execute adminDbExecuteFunc,
) func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		commandBody := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
		if commandBody == "" {
			ds.ChannelMessageSend(mc.ChannelID, "Query cannot be empty.")
			return false
		}

		response, err := execute(mc.Author.ID, commandBody)
		if err != nil {
			ds.ChannelMessageSend(mc.ChannelID, "Could not execute the query: "+err.Error())
			return false
		}

		if len(response) > discordMessageMaxLength {
			fileMessageSend(ds, mc.ChannelID, "Query result", "result.tsv", response)
		} else {
			ds.ChannelMessageSend(mc.ChannelID, response)
		}

		return true
	}
}

func answerSetServerProperty(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
	fs := flag.NewFlagSet("setserverprop", flag.ContinueOnError)
	id := fs.String("id", "", "Server ID")
	name := fs.String("name", "", "Property name")
	value := fs.String("value", "", "Property value")
	args := strings.Split(commandBody, " ")
	err := fs.Parse(args)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "Could not parse the flags: "+err.Error())
		return false
	}
	err = serverDS.setServerProperty(*id, *name, *value)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "Could not save the property: "+err.Error())
		return false
	}
	ds.ChannelMessageSend(mc.ChannelID, commandSuccessMessage)
	return true
}

func answerAnnounce(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	commandBody := strings.TrimSpace(commandPrefixRegex.ReplaceAllString(mc.Content, ""))
	properties, err := serverDS.getServerProperties(serverPropAnnounceHere)
	if err != nil {
		ds.ChannelMessageSend(mc.ChannelID, "Could not get server properties: "+err.Error())
		return false
	}
	log.Println("Server properties", properties)

	errors := ""
	for _, prop := range properties {
		_, err = ds.ChannelMessageSend(prop.PropertyValue, commandBody)
		log.Println("Sending message to channel", prop.PropertyValue, "in server", prop.ServerID, "with content", commandBody)
		if err != nil {
			errors += fmt.Sprintf("Could not send message to channel %s in server %s: %s\n", prop.PropertyValue, prop.ServerID, err)
		}
	}

	if errors != "" {
		ds.ChannelMessageSendEmbed(mc.ChannelID, &discordgo.MessageEmbed{
			Title:       "Errors while announcing",
			Description: errors,
		})
	} else {
		ds.ChannelMessageSend(mc.ChannelID, commandSuccessMessage)
	}
	return errors == ""
}

func answerDbBackup(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := doDbBackup(ds)
	adminNotifyIfErr("dbBackup", err, ds)
	return err == nil
}

func answerRuntimeStats(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	msg := fmt.Sprintf("Number of CPUs: %d\n", runtime.NumCPU())
	msg += fmt.Sprintf("Number of goroutines: %d\n", runtime.NumGoroutine())
	msg += fmt.Sprintf("Current allocated memory: %.2f MBs\n", float64(mem.Alloc)/1_000_000)
	msg += fmt.Sprintf("Total allocated memory: %.2f MBs\n", float64(mem.TotalAlloc)/1_000_000)
	msg += fmt.Sprintf("System memory reserved: %.2f MBs\n", float64(mem.Sys)/1_000_000)
	msg += fmt.Sprintf("Number of memory allocations: %d\n", mem.Mallocs)
	msg += fmt.Sprintf("GC Pause Time (ms): %.2f\n", float64(mem.PauseTotalNs)/1_000_000)
	msg += fmt.Sprintf("GC Pause Count: %d\n", mem.NumGC)
	ds.ChannelMessageSendEmbed(mc.ChannelID, &discordgo.MessageEmbed{
		Title:       "Runtime stats",
		Description: msg,
	})
	return true
}

func genericListCommands(ds *discordgo.Session, mc *discordgo.MessageCreate, onlyGlobal, includeGlobal bool, responseTitle string) bool {
	var input paginatedQueryInput
	if err := parseCommandArgs(&input, mc.Content); err != nil {
		ds.ChannelMessageSend(mc.ChannelID, err.Error())
		return false
	}

	guildId := mc.GuildID
	if onlyGlobal {
		guildId = ""
	}

	keys, err := commandDS.paginatedSimpleCommandKeys(guildId, includeGlobal, input.Page, 50, input.Query)
	serverNotifyIfErr("answerListCommands::"+responseTitle, err, mc.GuildID, ds)
	if len(keys) != 0 {
		tableStr := formatInColumns(keys, 2, false)
		ds.ChannelMessageSendEmbed(mc.ChannelID, &discordgo.MessageEmbed{
			Title:       responseTitle + " - Page " + strconv.Itoa(input.Page),
			Description: "```" + tableStr + "```",
		})
	} else {
		ds.ChannelMessageSend(mc.ChannelID, "No commands found")
	}
	return err == nil
}

func answerListCommands(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	return genericListCommands(ds, mc, false, true, "All commands available")
}

func answerListGuildCommands(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	return genericListCommands(ds, mc, false, false, "All commands available in this server")
}

func answerListGlobalCommands(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	return genericListCommands(ds, mc, true, true, "All global commands available")
}

// ---------- Server commands ----------

func answerAbort(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := ds.Close()
	adminNotifyIfErr("abort", err, ds)
	abortChannel <- os.Interrupt
	return err == nil
}

func answerReboot(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	err := reboot()
	adminNotifyIfErr("reboot", err, ds)
	return err == nil
}

func answerShutdown(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	timeToWait, _ := processTimedCommand(mc.Content)
	ds.ChannelMessageSend(mc.ChannelID, fmt.Sprintf("Gotcha! will shutdown in %v", timeToWait))
	err := shutdown(timeToWait)
	adminNotifyIfErr("shutdown", err, ds)
	return err == nil
}

func answerAbortShutdown(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
	ds.ChannelMessageSend(mc.ChannelID, commandReceivedMessage)
	err := abortShutdown()
	adminNotifyIfErr("abortShutdown", err, ds)
	return err == nil
}

// Command wrappers

func adminOnly(wrapped command) command {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		if !isAdmin(mc.Author.ID) {
			ds.ChannelMessageSend(mc.ChannelID, userMustBeAdminMessage)
			return false
		}
		return wrapped(ds, mc, ctx)
	}
}

func modOnly(wrapped command) command {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		if !(isAdmin(mc.Author.ID) || isMod(ds, mc.Author.ID, mc.ChannelID)) {
			ds.ChannelMessageSend(mc.ChannelID, userMustBeModMessage)
			return false
		}
		return wrapped(ds, mc, ctx)
	}
}

func modOrDmOnly(wrapped command) command {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		if !(isAdmin(mc.Author.ID) || mc.GuildID == "" || isMod(ds, mc.Author.ID, mc.ChannelID)) {
			ds.ChannelMessageSend(mc.ChannelID, userMustBeModMessage)
			return false
		}
		return wrapped(ds, mc, ctx)
	}
}

func guildOnly(wrapped command) command {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		if mc.GuildID == globalGuildID {
			ds.ChannelMessageSend(mc.ChannelID, notAGuildMessage)
			return false
		}
		return wrapped(ds, mc, ctx)
	}
}

func notSpammable(wrapped command) command {
	return func(ds *discordgo.Session, mc *discordgo.MessageCreate, ctx context.Context) bool {
		if mc.GuildID == "" {
			return wrapped(ds, mc, ctx)
		}
		if isMod(ds, mc.Author.ID, mc.ChannelID) {
			return wrapped(ds, mc, ctx)
		}

		channelIsSpammable, err := commandDS.isChannelSpammable(mc.ChannelID)
		adminNotifyIfErr("notSpammable::isChannelSpammable", err, ds)
		if !channelIsSpammable && isUserOnCooldown(mc.Author.ID) {
			ds.MessageReactionAdd(mc.ChannelID, mc.Message.ID, "❌")
			return false
		}

		return wrapped(ds, mc, ctx)
	}
}

// ---------- Cooldowns ----------

var lastUserCommandTime = map[string]time.Time{}

func resetUserCooldown(userID string) {
	lastUserCommandTime[userID] = time.Now()
}

func isUserOnCooldown(userID string) bool {
	lastTime, ok := lastUserCommandTime[userID]
	if !ok {
		return false
	}
	return time.Now().Before(lastTime.Add(commandCooldown))
}
