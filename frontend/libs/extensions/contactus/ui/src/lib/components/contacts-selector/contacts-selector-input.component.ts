import {
  Component,
  computed,
  EventEmitter,
  input,
  Output,
  signal,
  inject,
  ChangeDetectionStrategy,
} from '@angular/core';
import {
  IonButton,
  IonButtons,
  IonIcon,
  IonItem,
  IonItemDivider,
  IonItemGroup,
  IonLabel,
  IonSelect,
  IonSelectOption,
} from '@ionic/angular';
import {
  addSpace,
  IContactusSpaceDboAndID,
  IContactWithBrief,
  IContactWithBriefAndSpace,
} from '@sneat/extension-contactus-contract';
import { ContactTitlePipe } from '../../pipes';
import { ContactsListComponent } from '../contacts-list';
import { ContactsAsBadgesComponent } from '../members-as-badges';
import { IContactSelectorOptions } from './contacts-selector.interfaces';
import { ErrorLogger, IErrorLogger } from '@sneat/core';
import { ISpaceContext } from '@sneat/space-models';
import { ContactsSelectorService } from './contacts-selector.service';

@Component({
  selector: 'sneat-contacts-selector-input',
  templateUrl: 'contacts-selector-input.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ContactsListComponent,
    ContactTitlePipe,
    ContactsAsBadgesComponent,
    IonItemGroup,
    IonItemDivider,
    IonButtons,
    IonButton,
    IonIcon,
    IonLabel,
    IonItem,
    IonSelect,
    IonSelectOption,
  ],
})
export class ContactsSelectorInputComponent {
  private readonly errorLogger = inject<IErrorLogger>(ErrorLogger);
  private readonly contactsSelectorService = inject(ContactsSelectorService);

  // TODO: Is it duplicate of ContactInputComponent?
  protected readonly $contactusSpace = signal<
    IContactusSpaceDboAndID | undefined
  >(undefined);

  public readonly $space = input.required<ISpaceContext>();
  public readonly $contacts = input.required<
    readonly IContactWithBrief[] | undefined
  >();
  protected readonly $contactsWithSpace = computed(() => {
    const space = this.$space();
    return this.$contacts()?.map(addSpace(space));
  });
  public readonly $selectedContacts =
    input.required<readonly IContactWithBriefAndSpace[]>();

  public readonly $hasSelectedContacts = computed(
    () => !!this.$selectedContacts().length,
  );

  public readonly $max = input<number | undefined>(undefined);

  @Output() readonly selectedContactsChange = new EventEmitter<
    readonly IContactWithBriefAndSpace[]
  >();

  @Output() readonly removeMember = new EventEmitter<IContactWithBrief>();

  get selectedContactID(): string | undefined {
    const selectedContacts = this.$selectedContacts();
    return (selectedContacts.length && selectedContacts[0].id) || undefined;
  }

  protected selectContacts(event: Event): void {
    event.stopPropagation();
    event.preventDefault();
    // Fable refactoring: the required space context comes from the `$space`
    // input (ISpaceContext) — it is always present in both the embedded-host
    // and the standalone/routed usage. The former guard blocked on the
    // `$contactusSpace` signal which is never set in routed/standalone usage,
    // making the Add action a silent no-op. We now source the space from the
    // input and pass it to the modal via `componentProps.space` (which the
    // ContactsSelectorComponent requires to watch the space's contacts).
    const space = this.$space();
    if (!space) {
      return;
    }
    const options: IContactSelectorOptions = {
      selectedItems: this.$selectedContacts(),
      // items: from(
      // 	zipMapBriefsWithIDs(contactusSpace.dbo?.contacts)?.map((m) =>
      // 		contactContextFromBrief(m, space),
      // 	),
      // ),
      max: this.$max(),
      componentProps: { space },
    };
    this.contactsSelectorService
      .selectMultipleContacts(options)
      .then((selectedContacts) => {
        // this.$selectedContacts.set( selectedContacts || []);
        this.selectedContactsChange.emit(selectedContacts || []);
      })
      .catch(
        this.errorLogger.logErrorHandler('Failed to select members in modal'),
      );
  }

  onRemoveMember(member: IContactWithBrief): void {
    this.removeMember.emit(member);
  }

  onSelectedMembersChanged(
    members: readonly IContactWithBriefAndSpace[],
  ): void {
    this.selectedContactsChange.emit(members);
  }

  clear(): void {
    // this.selectedContacts = [];
    this.selectedContactsChange.emit([]);
  }
}
