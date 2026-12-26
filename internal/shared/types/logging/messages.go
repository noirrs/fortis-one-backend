package types

type LogMessage string

const (
	// Service lifecycle
	MsgServiceStarted = LogMessage("SERVICE_STARTED")
	MsgServiceStopped = LogMessage("SERVICE_STOPPED")
	MsgServiceError   = LogMessage("SERVICE_ENCOUNTERED_AN_ERROR")

	// Bootstrap
	MsgBootStart    = LogMessage("BOOTSTRAP_STARTED")
	MsgBootComplete = LogMessage("BOOTSTRAP_COMPLETED")
	MsgBootError    = LogMessage("BOOTSTRAP_ENCOUNTERED_AN_ERROR")

	// Config
	MsgConfigLoadStart        = LogMessage("CONFIG_LOAD_STARTED")
	MsgConfigLoadComplete     = LogMessage("CONFIG_LOAD_COMPLETED")
	MsgConfigLoadError        = LogMessage("CONFIG_LOAD_ENCOUNTERED_AN_ERROR")
	MsgConfigValidateStart    = LogMessage("CONFIG_VALIDATION_STARTED")
	MsgConfigValidateComplete = LogMessage("CONFIG_VALIDATION_COMPLETED")

	// Database
	MsgDBConnectStart    = LogMessage("DATABASE_CONNECTION_STARTED")
	MsgDBConnectComplete = LogMessage("DATABASE_CONNECTION_COMPLETED")
	MsgDBConnectError    = LogMessage("DATABASE_CONNECTION_ENCOUNTERED_AN_ERROR")

	// HTTP
	MsgHTTPRequestReceived = LogMessage("HTTP_REQUEST_RECEIVED")
	MsgHTTPResponseSent    = LogMessage("HTTP_RESPONSE_SENT")
	MsgHTTPError           = LogMessage("HTTP_ENCOUNTERED_AN_ERROR")

	// Cache
	MsgCacheHit   = LogMessage("CACHE_HIT")
	MsgCacheMiss  = LogMessage("CACHE_MISS")
	MsgCacheError = LogMessage("CACHE_ENCOUNTERED_AN_ERROR")

	// Auth
	MsgAuthSuccess = LogMessage("AUTHENTICATION_SUCCESSFUL")
	MsgAuthFailure = LogMessage("AUTHENTICATION_FAILED")

	// Jobs
	MsgJobQueued    = LogMessage("JOB_QUEUED")
	MsgJobStarted   = LogMessage("JOB_STARTED")
	MsgJobCompleted = LogMessage("JOB_COMPLETED")
	MsgJobFailed    = LogMessage("JOB_FAILED")

	// External
	MsgExternalAPICallStart    = LogMessage("EXTERNAL_API_CALL_STARTED")
	MsgExternalAPICallComplete = LogMessage("EXTERNAL_API_CALL_COMPLETED")
	MsgExternalAPICallError    = LogMessage("EXTERNAL_API_CALL_ENCOUNTERED_AN_ERROR")

	// Metrics
	MsgMetricsReported = LogMessage("METRICS_REPORTED")

	// FSM
	MsgFSMTransitionStarted      = LogMessage("FSM_TRANSITION_STARTED")
	MsgFSMTransitionCompleted    = LogMessage("FSM_TRANSITION_COMPLETED")
	MsgFSMTransitionError        = LogMessage("FSM_TRANSITION_ENCOUNTERED_AN_ERROR")
	MsgFSMStateAdded             = LogMessage("FSM_STATE_ADDED")
	MsgFSMTransitionAllowed      = LogMessage("FSM_TRANSITION_ALLOWED")
	MsgFSMInitialStateSet        = LogMessage("FSM_INITIAL_STATE_SET")
	MsgFSMForceSetStateStarted   = LogMessage("FSM_FORCE_SET_STATE_STARTED")
	MsgFSMForceSetStateCompleted = LogMessage("FSM_FORCE_SET_STATE_COMPLETED")
	MsgFSMForceSetStateError     = LogMessage("FSM_FORCE_SET_STATE_ENCOUNTERED_AN_ERROR")

	// User module
	MsgUserCreated         = LogMessage("USER_CREATED")
	MsgUserUpdated         = LogMessage("USER_UPDATED")
	MsgUserDeleted         = LogMessage("USER_DELETED")
	MsgUserNotFound        = LogMessage("USER_NOT_FOUND")
	MsgUserExists          = LogMessage("USER_ALREADY_EXISTS")
	MsgUserInserted        = LogMessage("USER_INSERTED")
	MsgUserInsertionFailed = LogMessage("USER_INSERTION_FAILED")

	// Passcode module
	MsgPasscodeCreateFailed           = LogMessage("PASSCODE_CREATE_FAILED")
	MsgPasscodeGetFailed              = LogMessage("PASSCODE_GET_FAILED")
	MsgPasscodeGetByNameFailed        = LogMessage("PASSCODE_GET_BY_NAME_FAILED")
	MsgPasscodeGetByAccessLevelFailed = LogMessage("PASSCODE_GET_BY_ACCESS_LEVEL_FAILED")
	MsgPasscodeDecodeFailed           = LogMessage("PASSCODE_DECODE_FAILED")
	MsgPasscodeDeleteFailed           = LogMessage("PASSCODE_DELETE_FAILED")
	MsgPasscodeUpdateFailed           = LogMessage("PASSCODE_UPDATE_FAILED")

	// Matrix grid
	MsgGridGenerateFailed = LogMessage("MATRIX_GRID_GENERATE_FAILED")

	// Auth handlers
	MsgKnockReceived        = LogMessage("AUTH_KNOCK_RECEIVED")
	MsgKnockFailed          = LogMessage("AUTH_KNOCK_FAILED")
	MsgKnockConfirmed       = LogMessage("AUTH_KNOCK_TELEGRAM_CONFIRMED")
	MsgKnockExpired         = LogMessage("AUTH_KNOCK_WINDOW_EXPIRED")
	MsgMatrixVerifyFailed   = LogMessage("AUTH_MATRIX_VERIFY_FAILED")
	MsgMatrixVerifySuccess  = LogMessage("AUTH_MATRIX_VERIFY_SUCCESS")
	MsgPasscodeLoginFailed  = LogMessage("AUTH_PASSCODE_LOGIN_FAILED")
	MsgPasscodeLoginSuccess = LogMessage("AUTH_PASSCODE_LOGIN_SUCCESS")
	MsgSessionRevoked       = LogMessage("AUTH_SESSION_REVOKED")
	MsgAdminPasscodeCreated = LogMessage("AUTH_ADMIN_PASSCODE_CREATED")
	MsgAdminPasscodeDeleted = LogMessage("AUTH_ADMIN_PASSCODE_DELETED")

	// Session module
	MsgSessionCreateFailed           = LogMessage("SESSION_CREATE_FAILED")
	MsgSessionGetFailed              = LogMessage("SESSION_GET_FAILED")
	MsgSessionDeleteFailed           = LogMessage("SESSION_DELETE_FAILED")
	MsgSessionDeleteByPasscodeFailed = LogMessage("SESSION_DELETE_BY_PASSCODE_FAILED")
	MsgSessionUpdateFailed           = LogMessage("SESSION_UPDATE_FAILED")

	// Setup module
	MsgSetupRootCreated      = LogMessage("SETUP_ROOT_PASSCODE_CREATED")
	MsgSetupRootCreateFailed = LogMessage("SETUP_ROOT_PASSCODE_CREATE_FAILED")
	MsgSetupGridGenerated    = LogMessage("SETUP_GRID_GENERATED")

	// Macros module
	MsgMacroTemplateUpdated  = LogMessage("MACRO_TEMPLATE_UPDATED")
	MsgMacroInstanceCreated  = LogMessage("MACRO_INSTANCE_CREATED")
	MsgMacroLogged           = LogMessage("MACRO_LOGGED")
	MsgMacroCascade          = LogMessage("MACRO_CASCADE")
	MsgMacroParseFailed      = LogMessage("MACRO_PARSE_FAILED")
	MsgMacroParseDisabled    = LogMessage("MACRO_PARSE_DISABLED")
	MsgMacroParseUnavailable = LogMessage("MACRO_PARSE_UNAVAILABLE")

	// Security notices
	MsgSecurityCFRuleUpdated       = LogMessage("SECURITY_CF_WAF_RULE_UPDATED")
	MsgSecurityCFRuleReset         = LogMessage("SECURITY_CF_WAF_RULE_RESET")
	MsgSecurityCFRuleUpdateFailed  = LogMessage("SECURITY_CF_WAF_RULE_UPDATE_FAILED")
	MsgSecurityCFSetupWindowOpened = LogMessage("SECURITY_CF_WAF_SETUP_WINDOW_OPENED")
	MsgSecuritySetupTimerExpired   = LogMessage("SECURITY_SETUP_TIMER_EXPIRED_WAF_CLOSED")
	MsgSecurityKnockKeyRotated     = LogMessage("SECURITY_KNOCK_KEY_ROTATED")
	MsgSecurityDataKeyRotated      = LogMessage("SECURITY_DATA_KEY_ROTATED")
	MsgSecurityIPAllowlisted       = LogMessage("SECURITY_IP_ALLOWLISTED")
	MsgSecurityIPBlocked           = LogMessage("SECURITY_IP_BLOCKED")
	MsgSecuritySuspiciousRequest   = LogMessage("SECURITY_SUSPICIOUS_REQUEST_DETECTED")

	// Contacts module
	MsgContactCreated       = LogMessage("CONTACT_CREATED")
	MsgContactUpdated       = LogMessage("CONTACT_UPDATED")
	MsgContactDeleted       = LogMessage("CONTACT_DELETED")
	MsgContactActivityAdded = LogMessage("CONTACT_ACTIVITY_ADDED")

	// Logistics / GroundOps module
	MsgGroundOpsTemplateCreated   = LogMessage("GROUNDOPS_TEMPLATE_CREATED")
	MsgGroundOpsTemplateUpdated   = LogMessage("GROUNDOPS_TEMPLATE_UPDATED")
	MsgGroundOpsTemplateDeleted   = LogMessage("GROUNDOPS_TEMPLATE_DELETED")
	MsgGroundOpsMissionCreated    = LogMessage("GROUNDOPS_MISSION_CREATED")
	MsgGroundOpsMissionDeleted    = LogMessage("GROUNDOPS_MISSION_DELETED")
	MsgGroundOpsMaterializeRun    = LogMessage("GROUNDOPS_MATERIALIZE_RUN")
	MsgGroundOpsMaterializeFailed = LogMessage("GROUNDOPS_MATERIALIZE_FAILED")
	MsgGroundOpsCascade           = LogMessage("GROUNDOPS_CASCADE")
	MsgGroundOpsHandlerFailed     = LogMessage("GROUNDOPS_HANDLER_FAILED")

	MsgTrainingProgramCreated    = LogMessage("TRAINING_PROGRAM_CREATED")
	MsgTrainingProgramUpdated    = LogMessage("TRAINING_PROGRAM_UPDATED")
	MsgTrainingProgramDeleted    = LogMessage("TRAINING_PROGRAM_DELETED")
	MsgTrainingProgramActivated  = LogMessage("TRAINING_PROGRAM_ACTIVATED")
	MsgTrainingMaterializeRun    = LogMessage("TRAINING_MATERIALIZE_RUN")
	MsgTrainingInstanceLogged    = LogMessage("TRAINING_INSTANCE_LOGGED")
	MsgTrainingInstanceStatusSet = LogMessage("TRAINING_INSTANCE_STATUS_SET")
	MsgPersonalRecordCreated     = LogMessage("PERSONAL_RECORD_CREATED")
	MsgPersonalRecordUpdated     = LogMessage("PERSONAL_RECORD_UPDATED")
	MsgPersonalRecordDeleted     = LogMessage("PERSONAL_RECORD_DELETED")
	MsgInjuryCreated             = LogMessage("INJURY_CREATED")
	MsgInjuryUpdated             = LogMessage("INJURY_UPDATED")
	MsgInjuryDeleted             = LogMessage("INJURY_DELETED")
	MsgInjuryProgressAppended    = LogMessage("INJURY_PROGRESS_APPENDED")
	MsgDisciplineComputed        = LogMessage("DISCIPLINE_COMPUTED")

	MsgStudyBlockCreated     = LogMessage("STUDY_BLOCK_CREATED")
	MsgStudyBlockUpdated     = LogMessage("STUDY_BLOCK_UPDATED")
	MsgStudyBlockDeleted     = LogMessage("STUDY_BLOCK_DELETED")
	MsgStudyMaterializeRun   = LogMessage("STUDY_MATERIALIZE_RUN")
	MsgStudySessionLogged    = LogMessage("STUDY_SESSION_LOGGED")
	MsgStudySessionStatusSet = LogMessage("STUDY_SESSION_STATUS_SET")

	MsgGoalCreated            = LogMessage("GOAL_CREATED")
	MsgGoalUpdated            = LogMessage("GOAL_UPDATED")
	MsgGoalDeleted            = LogMessage("GOAL_DELETED")
	MsgHabitCreated           = LogMessage("HABIT_CREATED")
	MsgHabitUpdated           = LogMessage("HABIT_UPDATED")
	MsgHabitDeleted           = LogMessage("HABIT_DELETED")
	MsgHabitMaterializeRun    = LogMessage("HABIT_MATERIALIZE_RUN")
	MsgHabitInstanceStatusSet = LogMessage("HABIT_INSTANCE_STATUS_SET")
	MsgGoalsHandlerFailed     = LogMessage("GOALS_HANDLER_FAILED")

	// Logistics Documents
	MsgDocumentCreated          = LogMessage("DOCUMENT_CREATED")
	MsgDocumentUpdated          = LogMessage("DOCUMENT_UPDATED")
	MsgDocumentDeleted          = LogMessage("DOCUMENT_DELETED")
	MsgDocumentPrepAdded        = LogMessage("DOCUMENT_PREP_ADDED")
	MsgDocumentExpiryRecomputed = LogMessage("DOCUMENT_EXPIRY_RECOMPUTED")

	// Academia module
	MsgCourseCreated            = LogMessage("COURSE_CREATED")
	MsgCourseUpdated            = LogMessage("COURSE_UPDATED")
	MsgCourseDeleted            = LogMessage("COURSE_DELETED")
	MsgCourseCascade            = LogMessage("COURSE_CASCADE")
	MsgAssessmentCreated        = LogMessage("ASSESSMENT_CREATED")
	MsgAssessmentUpdated        = LogMessage("ASSESSMENT_UPDATED")
	MsgAssessmentDeleted        = LogMessage("ASSESSMENT_DELETED")
	MsgAssessmentPrepAdded      = LogMessage("ASSESSMENT_PREP_ADDED")
	MsgAssessmentDateRecomputed = LogMessage("ASSESSMENT_DATE_RECOMPUTED")
	MsgAcademiaHandlerFailed    = LogMessage("ACADEMIA_HANDLER_FAILED")

	// Logistics Side Quests
	MsgSideQuestCreated = LogMessage("SIDE_QUEST_CREATED")
	MsgSideQuestUpdated = LogMessage("SIDE_QUEST_UPDATED")
	MsgSideQuestDeleted = LogMessage("SIDE_QUEST_DELETED")

	// Logistics Milestones
	MsgMilestoneCreated        = LogMessage("MILESTONE_CREATED")
	MsgMilestoneUpdated        = LogMessage("MILESTONE_UPDATED")
	MsgMilestoneDeleted        = LogMessage("MILESTONE_DELETED")
	MsgMilestonePrepAdded      = LogMessage("MILESTONE_PREP_ADDED")
	MsgMilestoneDateRecomputed = LogMessage("MILESTONE_DATE_RECOMPUTED")

	// LMS (Canvas) integration
	MsgLMSCourseApproved = LogMessage("LMS_COURSE_APPROVED")
	MsgLMSCourseRemoved  = LogMessage("LMS_COURSE_REMOVED")
	MsgLMSSyncStarted    = LogMessage("LMS_SYNC_STARTED")
	MsgLMSSyncCourseOK   = LogMessage("LMS_SYNC_COURSE_OK")
	MsgLMSSyncCourseFail = LogMessage("LMS_SYNC_COURSE_FAIL")
	MsgLMSSyncCompleted  = LogMessage("LMS_SYNC_COMPLETED")
	MsgLMSDisabled       = LogMessage("LMS_DISABLED")
	MsgLMSHandlerFailed  = LogMessage("LMS_HANDLER_FAILED")
)
