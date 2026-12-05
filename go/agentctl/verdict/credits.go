package verdict

// CreditsRequired is the error_code of a turn the API refused because the account has no usage credits for the model; a StopFailure
// event keeps it as error_code. No window's reset lifts it.
const CreditsRequired = "credits_required"
