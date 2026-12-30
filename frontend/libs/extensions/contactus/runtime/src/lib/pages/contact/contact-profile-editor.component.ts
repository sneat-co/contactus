import { HttpErrorResponse } from '@angular/common/http';
import {
  afterRenderEffect,
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  ElementRef,
  inject,
  input,
  OnInit,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import {
  IonButton,
  IonInput,
  IonItem,
  IonList,
  IonNote,
  IonSpinner,
} from '@ionic/angular';
import {
  IContactProfile,
  IContactProfileNames,
  IContactProfileRef,
} from '../../services/contact-profile';
import { ContactService } from '../../services/contact-service';
import { profileDisplayName } from './profile-display-name';

const nameFields = [
  { key: 'firstName', label: 'First name' },
  { key: 'middleName', label: 'Middle name' },
  { key: 'lastName', label: 'Last name' },
  { key: 'nickname', label: 'Nickname' },
  { key: 'fullName', label: 'Full name' },
] as const;

type NameField = keyof IContactProfileNames;
const maxNameLength = 50; // Match the existing Angular names form and web API.
type ErrorAction = 'retry' | 'edit' | 'reload' | 'close';

interface ProfileError {
  readonly message: string;
  readonly action: ErrorAction;
}

function requestError(error: unknown, operation: 'load' | 'save', retry: 'retry' | 'reload'): ProfileError {
  if (error instanceof HttpErrorResponse) {
    switch (error.status) {
      case 400:
        return operation === 'save'
          ? { action: 'edit', message: 'These names could not be saved. Check the names and review again.' }
          : { action: 'close', message: 'This contact could not be opened.' };
      case 401:
      case 403:
        return { action: 'close', message: 'You no longer have permission to edit this contact.' };
      case 404:
        return { action: 'close', message: 'This contact is no longer available.' };
      case 409:
        if (operation === 'save') {
          return { action: 'reload', message: 'This contact changed while you were editing. Reload and review your changes again.' };
        }
        break;
    }
    if (error.status >= 400 && error.status < 500 && error.status !== 408 && error.status !== 429) {
      return { action: 'close', message: 'This contact could not be edited.' };
    }
  }
  return {
    action: retry,
    message: operation === 'save' ? 'Changes could not be saved. Try again.' : 'Contact details could not be loaded.',
  };
}

@Component({
  selector: 'sneat-contact-profile-editor',
  templateUrl: './contact-profile-editor.component.html',
  imports: [IonButton, IonInput, IonItem, IonList, IonNote, IonSpinner],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styles: `
    :host {
      display: block;
      margin-inline: auto;
      max-width: 40rem;
      padding: 1rem;
    }
    form h2, section h2 {
      margin-block-start: 0;
    }
    .changed-value {
      display: block;
      overflow-wrap: anywhere;
      white-space: pre-wrap;
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      justify-content: flex-end;
      gap: .25rem;
      margin-block-start: 1rem;
    }
    .review-actions {
      flex-wrap: nowrap;
    }
    .review-actions ion-button {
      --padding-start: .55rem;
      --padding-end: .55rem;
      min-inline-size: 44px;
      min-block-size: 44px;
      margin: 0;
    }
    .review-actions ion-button::part(native) {
      min-block-size: 44px;
    }
    .short-save-label {
      display: none;
    }
    @media (max-width: 359px) {
      .full-save-label {
        display: none;
      }
      .short-save-label {
        display: inline;
      }
    }
  `,
})
export class ContactProfileEditorComponent implements OnInit {
  readonly contactRef = input.required<IContactProfileRef>();
  readonly saved = output<IContactProfile>();
  readonly cancelled = output<void>();

  private readonly contactService = inject(ContactService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly $profile = signal<IContactProfile | undefined>(undefined);

  protected readonly $loading = signal(false);
  protected readonly $saving = signal(false);
  protected readonly $reviewing = signal(false);
  protected readonly $error = signal<ProfileError | undefined>(undefined);
  protected readonly nameFields = nameFields;
  protected readonly maxNameLength = maxNameLength;
  protected readonly $draft = signal<Required<IContactProfileNames>>({
    firstName: '',
    middleName: '',
    lastName: '',
    nickname: '',
    fullName: '',
  });
  protected readonly $canEdit = computed(() => !!this.$profile());
  protected readonly $changes = computed(() => {
    const profile = this.$profile();
    const draft = this.$draft();
    if (!profile) {
      return [];
    }
    return nameFields.flatMap(({ key, label }) => {
      const stored = profile[key] ?? '';
      const before = stored.trim();
      const after = draft[key].trim();
      const edited = before !== after || (draft[key] !== stored && after !== stored);
      return edited ? [{ key, label, before, after }] : [];
    });
  });
  protected readonly $nameTooLong = computed(() =>
    this.$changes().find(({ after }) => after.length > maxNameLength)?.label,
  );
  protected readonly $hasLegacyPadding = computed(() => {
    const profile = this.$profile();
    return !!profile && nameFields.some(({ key }) => {
      const stored = profile[key] ?? '';
      return stored !== stored.trim() &&
        (key !== 'nickname' || this.$changes().some((change) => change.key === 'nickname'));
    });
  });
  protected readonly $preservedFullName = computed(() => {
    const fullName = this.$profile()?.fullName?.trim();
    return fullName && !this.$changes().some(({ key, after }) => key === 'fullName' && after !== fullName)
      ? fullName : undefined;
  });

  protected readonly $reviewRows = computed(() => {
    const changes = this.$changes();
    const profile = this.$profile();
    if (!profile || !changes.length) {
      return changes;
    }
    const names = {
      ...profile,
      firstName: profile.firstName.trim(),
      lastName: profile.lastName.trim(),
      middleName: profile.middleName?.trim(),
      fullName: profile.fullName?.trim(),
    };
    for (const { key, after } of changes) {
      names[key] = after;
    }
    const after = profileDisplayName(names) || profile.fallbackTitle || 'Contact';
    return profile.title === after
      ? changes
      : [...changes, { key: 'title', label: 'Display name', before: profile.title, after }];
  });
  protected readonly $missingName = computed(() => {
    const profile = this.$profile();
    if (!profile || profile.hasRetainedName) {
      return false;
    }
    return !nameFields.some(({ key }) => this.$draft()[key].trim());
  });

  private readonly editTitle = viewChild<ElementRef<HTMLHeadingElement>>('editTitle');
  private readonly reviewTitle = viewChild<ElementRef<HTMLHeadingElement>>('reviewTitle');

  private readonly loadingTitle = viewChild<ElementRef<HTMLHeadingElement>>('loadingTitle');
  private readonly requestErrorMessage = viewChild<ElementRef<HTMLParagraphElement>>('requestError');

  constructor() {
    afterRenderEffect(() => {
      const target = this.requestErrorMessage() ?? this.loadingTitle() ??
        this.reviewTitle() ?? this.editTitle();
      target?.nativeElement.focus();
    });
  }

  ngOnInit(): void {
    this.loadProfile();
  }

  protected setDraftField(key: NameField, value: string): void {
    this.$draft.update((draft) => ({ ...draft, [key]: value }));
  }

  protected review(event: Event): void {
    event.preventDefault();
    if (this.$changes().length && !this.$missingName() && !this.$nameTooLong()) {
      this.$error.set(undefined);
      this.$reviewing.set(true);
    }
  }

  protected loadProfile(keepChanges = false): void {
    if (this.$loading() || this.$saving()) {
      return;
    }
    const retained = keepChanges ? this.$changes() : [];
    this.$loading.set(true);
    this.$error.set(undefined);
    this.contactService
      .getContactProfile(this.contactRef())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (profile) => {
          const draft = {
            firstName: profile.firstName,
            middleName: profile.middleName ?? '',
            lastName: profile.lastName,
            nickname: profile.nickname,
            fullName: profile.fullName ?? '',
          };
          for (const { key, after } of retained) {
            draft[key] = after;
          }
          this.$profile.set(profile);
          this.$draft.set(draft);
          this.$reviewing.set(false);
          this.$loading.set(false);
        },
        error: (error: unknown) => {
          this.$loading.set(false);
          this.$error.set(requestError(error, 'load', keepChanges ? 'reload' : 'retry'));
        },
      });
  }

  protected save(): void {
    const profile = this.$profile();
    const changes = this.$changes();
    const action = this.$error()?.action;
    if (!profile || !changes.length || this.$missingName() || this.$nameTooLong() || this.$saving() ||
        (action && action !== 'retry')) {
      return;
    }
    this.$saving.set(true);
    this.$error.set(undefined);
    this.contactService
      .saveContactProfile({
        ...this.contactRef(),
        expectedRevision: profile.revision,
        changes: Object.fromEntries(changes.map(({ key, after }) => [key, after])),
      })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (saved) => {
          this.$saving.set(false);
          this.saved.emit(saved);
        },
        error: (error: unknown) => {
          this.$saving.set(false);
          this.$error.set(requestError(error, 'save', 'retry'));
        },
      });
  }
}
