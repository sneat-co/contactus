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

const nameFields = [
  { key: 'firstName', label: 'First name' },
  { key: 'lastName', label: 'Last name' },
  { key: 'nickname', label: 'Nickname' },
] as const;

type NameField = keyof IContactProfileNames;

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
  protected readonly $stale = signal(false);
  protected readonly $error = signal('');
  protected readonly nameFields = nameFields;
  protected readonly $draft = signal<IContactProfileNames>({
    firstName: '',
    lastName: '',
    nickname: '',
  });
  protected readonly $canEdit = computed(() => !!this.$profile());
  protected readonly $changes = computed(() => {
    const profile = this.$profile();
    const draft = this.$draft();
    return profile
      ? nameFields
          .map(({ key, label }) => ({
            key,
            label,
            before: profile[key],
            after: draft[key].trim(),
          }))
          .filter(({ before, after }) => before !== after)
      : [];
  });

  private readonly editTitle = viewChild<ElementRef<HTMLHeadingElement>>('editTitle');
  private readonly reviewTitle = viewChild<ElementRef<HTMLHeadingElement>>('reviewTitle');

  constructor() {
    afterRenderEffect(() => {
      const title = this.reviewTitle() ?? this.editTitle();
      title?.nativeElement.focus();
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
    if (this.$changes().length && !this.$stale()) {
      this.$error.set('');
      this.$reviewing.set(true);
    }
  }

  protected loadProfile(keepChanges = false): void {
    if (this.$loading() || this.$saving()) {
      return;
    }
    const retained = keepChanges ? this.$changes() : [];
    this.$loading.set(true);
    this.$error.set('');
    this.contactService
      .getContactProfile(this.contactRef())
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (profile) => {
          const draft = {
            firstName: profile.firstName,
            lastName: profile.lastName,
            nickname: profile.nickname,
          };
          for (const { key, after } of retained) {
            draft[key] = after;
          }
          this.$profile.set(profile);
          this.$draft.set(draft);
          this.$stale.set(false);
          this.$reviewing.set(false);
          this.$loading.set(false);
        },
        error: () => {
          this.$loading.set(false);
          this.$error.set('Contact details could not be loaded.');
        },
      });
  }

  protected save(): void {
    const profile = this.$profile();
    const changes = this.$changes();
    if (!profile || !changes.length || this.$saving() || this.$stale()) {
      return;
    }
    this.$saving.set(true);
    this.$error.set('');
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
          if (error instanceof HttpErrorResponse && error.status === 409) {
            this.$stale.set(true);
            this.$error.set('This contact changed while you were editing. Reload and review your changes again.');
          } else {
            this.$error.set('Changes could not be saved. Try again.');
          }
        },
      });
  }
}
