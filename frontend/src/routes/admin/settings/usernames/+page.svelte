<script lang="ts">
  import Card from "@/components/card.svelte";
  import CheckboxCard from "@/components/checkbox-card.svelte";
  import Icon from "@/components/icon.svelte";
  import Input from "@/components/input.svelte";
  import NumberField from "@/components/number-field.svelte";
  import SettingsForm from "@/components/settings-form.svelte";
  import { Label } from "@/components/ui/label";
  import { validateUsername, type UsernameRules } from "@/username";
  import { getSettingsContext } from "../context.svelte";

  type CharacterKey = Exclude<keyof UsernameRules, "min_length" | "max_length">;

  interface CharacterRule {
    key: CharacterKey;
    title: string;
    description: string;
  }

  const characterRules: CharacterRule[] = [
    {
      key: "allow_dots",
      title: "Allow dots",
      description: "Dots may not appear twice in a row.",
    },
    {
      key: "allow_underscore",
      title: "Allow underscores",
      description: "Underscores may appear anywhere in a username.",
    },
    {
      key: "allow_dash",
      title: "Allow dashes",
      description:
        "Dashes may not start or end a username or appear twice in a row.",
    },
    {
      key: "allow_spaces",
      title: "Allow spaces",
      description: "Spaces at the start or end of a username are trimmed.",
    },
  ];

  const settings = getSettingsContext();

  const toLengths = (rules: UsernameRules) => ({
    min_length: String(rules.min_length),
    max_length: String(rules.max_length),
  });

  const toCharacters = (rules: UsernameRules) =>
    Object.fromEntries(
      characterRules.map(({ key }) => [key, rules[key]]),
    ) as Record<CharacterKey, boolean>;

  let lengths = $state(toLengths(settings.current!.username_settings));
  let characters = $state(toCharacters(settings.current!.username_settings));
  let sample = $state("");

  const rules = $derived<UsernameRules>({
    min_length: Number(lengths.min_length),
    max_length: Number(lengths.max_length),
    ...characters,
  });

  const dirty = $derived(
    (Object.keys(rules) as (keyof UsernameRules)[]).some(
      (key) => rules[key] !== settings.current!.username_settings[key],
    ),
  );

  const issue = $derived.by(() => {
    if (
      !Number.isInteger(rules.min_length) ||
      !Number.isInteger(rules.max_length)
    ) {
      return "Every field must be a whole number";
    }

    if (rules.min_length < 1 || rules.max_length > 64) {
      return "Usernames must be between 1 and 64 characters long";
    }

    if (rules.max_length < rules.min_length) {
      return "The maximum length must be greater than the minimum length";
    }

    return null;
  });

  const sampleError = $derived(
    sample && !issue ? validateUsername(sample, rules) : null,
  );

  const save = () => settings.update({ username_settings: rules });

  const discard = () => {
    lengths = toLengths(settings.current!.username_settings);
    characters = toCharacters(settings.current!.username_settings);
  };
</script>

<SettingsForm
  title="Username Settings"
  description="Set the rules every new username must meet"
  {dirty}
  {issue}
  onsave={save}
  ondiscard={discard}
>
  <Card
    title="Username Policy"
    icon="user"
    description="Existing usernames are never revalidated, changes only apply the next time a username is set."
  >
    <div class="mt-6 flex flex-col sm:flex-row gap-5 sm:gap-6">
      <NumberField
        bind:value={lengths.min_length}
        id="min_length"
        label="Minimum Length"
        min={1}
        max={64}
      />
      <NumberField
        bind:value={lengths.max_length}
        id="max_length"
        label="Maximum Length"
        min={1}
        max={64}
      />
    </div>

    {#if issue}
      <p class="mt-4 flex items-start gap-2 text-sm text-danger">
        <Icon icon="alert-triangle" class="mt-0.5" />
        {issue}
      </p>
    {/if}
  </Card>

  <Card
    title="Allowed Characters"
    icon="letter-case"
    description="Letters and numbers are always allowed, and every username needs at least one letter."
  >
    <div class="mt-6 grid gap-2 sm:grid-cols-2">
      {#each characterRules as rule (rule.key)}
        <CheckboxCard bind:checked={characters[rule.key]} title={rule.title}>
          {rule.description}
        </CheckboxCard>
      {/each}
    </div>
  </Card>

  <Card
    title="Try a Username"
    icon="search"
    description="Check a username against the rules above before saving them."
  >
    <div class="mt-6 grid gap-2">
      <Label for="sample">Username</Label>
      <Input
        bind:value={sample}
        id="sample"
        class="font-mono"
        autocomplete="off"
        spellcheck="false"
      />
    </div>

    {#if sample && !issue}
      {#if sampleError}
        <p class="mt-3 flex items-start gap-2 text-sm text-danger">
          <Icon icon="x" class="mt-0.5" />
          {sampleError}
        </p>
      {:else}
        <p class="mt-3 flex items-start gap-2 text-sm text-success">
          <Icon icon="check" class="mt-0.5" />
          This username is allowed
        </p>
      {/if}
    {/if}
  </Card>
</SettingsForm>
