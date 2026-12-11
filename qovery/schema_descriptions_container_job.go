package qovery

// Descriptions shared by qovery_container and qovery_job, and by their data sources. A resource
// appends its write-side constraint and its default and limits; a data source uses the base
// sentence alone.

const (
	containerResourceDescription = "Manages a Qovery container: a service that runs a prebuilt image from a container registry, or an image Qovery builds from a Git repository, in its environment."
	jobResourceDescription       = "Manages a Qovery job: a cron job that runs on a schedule, or a lifecycle job that runs when its environment starts, stops or is deleted."
)

// Image attributes of qovery_container and of the image source of qovery_job.
const (
	containerImageRegistryIDDescription = "ID of the `qovery_container_registry` the image is pulled from."
	containerImageNameDescription       = "Name of the image, without the tag, for example `nginx` or `my-org/my-app`."
	containerImageTagDescription        = "Tag of the image, for example `v1.2.3`."
)

const containerAutoDeployDescription = "Whether Qovery redeploys the container on every push to the branch of its `source.git_repository`, or on every new image tag for a registry image."

// Git repository source of qovery_container. A container switches between a registry image and a
// Git repository source in place.
const (
	containerImageGitSourceNote = " Set it for a container that runs a registry image. " +
		"On a container with `source.git_repository`, leave it out: it reports the image Qovery last built, " +
		"and before the first build the cluster registry, the repository name and the tag `pending-first-build`."
	containerSourceDescription = "Source Qovery builds the container image from, instead of a registry image."
	containerSourceWriteNote   = " Set either `source` or `registry_id`, `image_name` and `tag`: changing from one to the other updates the container in place, " +
		"keeping its id, volumes and built-in variables, and the next deployment uses the new source."
	containerSourceGitRepositoryDescription = "Git repository with the Dockerfile Qovery builds the image from."
	containerSourceBranchDescription        = "Branch to build."
	containerGitSourceRootPathWriteNote     = " Use `/`, not an empty string, for the repository root."
	containerAutoDeployGitSourceNote        = " With `source.git_repository`, anyone who can push to the branch can deploy the container."
	containerAutoPreviewGitSourceNote       = " With `source.git_repository`, a preview builds the pull request's code, pull requests from forks included, and runs it with the environment's variables and secrets."
	containerAutoDeployDefaultNote          = "\n\t- Default: `true`, or `false` on a container with `source.git_repository`."
	containerBuildSettingsNote              = " Only for a container with `source.git_repository`."
	containerDeploymentRestrictionsNote     = " Only for a container with `source.git_repository`: remove it when switching to a registry image."
)

const (
	jobMaxDurationSecondsDescription = "Maximum run time of the job, in seconds: a job that runs longer is stopped and marked failed."
	jobMaxNbRestartDescription       = "Number of restarts allowed before the job is marked failed. `0` allows none."
	jobPortDescription               = "Port the health checks probe. It is not exposed outside the cluster."
	jobAutoDeployDescription         = "Whether Qovery redeploys the job on every new commit to its branch, or on every new image tag for an `image` source."
)

// Schedule and source of qovery_job.
const (
	jobScheduleDescription        = "Schedule of the job: a cron schedule, KEDA scalers, or the environment events that run it."
	jobScheduleWriteNote          = " Set either `cronjob`, `keda`, or at least one of `on_start`, `on_stop` and `on_delete`."
	jobOnStartDescription         = "Command the lifecycle job runs when the environment starts."
	jobOnStopDescription          = "Command the lifecycle job runs when the environment stops."
	jobOnDeleteDescription        = "Command the lifecycle job runs when the environment is deleted."
	jobLifecycleTypeDescription   = "Type of the lifecycle job. A cron or KEDA job has none."
	jobLifecycleTypeWriteNote     = " It can only be set at creation: changing it fails at plan time."
	jobLifecycleTypeDefaultNote   = "\n\t- Default: `" + jobLifecycleTypeDefault + "` for a lifecycle job, none for a cron or KEDA job."
	jobCronJobDescription         = "Cron job settings: the job runs `command` on `schedule`."
	jobCronJobScheduleDescription = "Cron expression of the schedule, for example `*/5 * * * *` for every 5 minutes."
	jobCronJobCommandDescription  = "Command the cron job runs."
	jobIconURIDefaultNote         = "\n\t- Default: `" + jobCronIconURIDefault + "` for a cron or KEDA job, `" + jobLifecycleIconURIDefault + "` for a lifecycle job."

	jobSourceDescription              = "Source of the job image: an image from a container registry, or a Dockerfile to build."
	jobSourceWriteNote                = " Set exactly one of `image` and `docker`."
	jobSourceImageDescription         = "Prebuilt image from a container registry."
	jobSourceDockerDescription        = "Image Qovery builds from a Dockerfile in a git repository."
	jobDockerfileRawDescription       = "Content of the Dockerfile, for a Dockerfile that is not in the repository."
	jobGitRepositoryDescription       = "Git repository the job is built from."
	jobGitRepositoryBranchDescription = "Branch to build."
	// The schema rejects "" in the configuration (see jobRootPathFromAPI).
	jobGitRepositoryRootPathWriteNote = " Use `/`, not an empty string, for the repository root."
)
