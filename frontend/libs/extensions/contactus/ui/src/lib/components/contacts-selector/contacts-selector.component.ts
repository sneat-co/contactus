import { TitleCasePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  EffectRef,
  Input,
  OnChanges,
  OnDestroy,
  OnInit,
  signal,
  SimpleChanges,
  inject,
  input,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  IonButton,
  IonButtons,
  IonCard,
  IonCardHeader,
  IonCardSubtitle,
  IonContent,
  IonFooter,
  IonHeader,
  IonIcon,
  IonItemDivider,
  IonLabel,
  IonSegment,
  IonSegmentButton,
  IonSpinner,
  IonText,
  IonToolbar,
  ModalController,
} from '@ionic/angular';
import { CONTACT_ROLES_BY_TYPE, ContactRolesByType } from '@sneat/app';
import { getFullName } from '@sneat/auth-models';
import { countryFlagEmoji } from '@sneat/components';
import {
  ClassName,
  ISelectItem,
  OverlayController,
  SelectFromListComponent,
  SelectorModalComponent,
} from '@sneat/ui';
import {
  CONTACTUS_SPACE_SERVICE,
  ContactIdAndDboWithSpaceRef,
  ContactRole,
  ContactType,
  IContactContext,
  IContactDbo,
  IContactWithBrief,
  IContactWithBriefAndSpace,
  IContactWithCheck,
  NewContactBaseDboAndSpaceRef,
} from '@sneat/extension-contactus-contract';
import {
  computeSpaceRefFromSpaceContext,
  ISpaceContext,
} from '@sneat/space-models';
import { BehaviorSubject, map, Subject, Subscription, takeUntil } from 'rxjs';
import { IContactAddEventArgs } from '../contact-events';
import { NewContactFormComponent } from '../contact-forms/new-contact';
import { ContactsComponent } from '../contacts-component/contacts.component';
import {
  NewCompanyFormComponent,
  NewContactFormCommand,
} from '../contact-forms/new-contact';
import { IContactSelectorOptions } from './contacts-selector.interfaces';

@Component({
  imports: [
    FormsModule,
    SelectFromListComponent,
    NewCompanyFormComponent,
    TitleCasePipe,
    TitleCasePipe,
    ContactsComponent,
    IonButton,
    IonLabel,
    IonSpinner,
    IonIcon,
    IonButtons,
    IonFooter,
    IonToolbar,
    IonContent,
    IonCard,
    IonSegment,
    IonSegmentButton,
    IonCardSubtitle,
    IonCardHeader,
    IonText,
    IonItemDivider,
    IonHeader,
    NewContactFormComponent,
  ],
  providers: [
    {
      provide: ClassName,
      useValue: 'ContactsSelectorComponent',
    },
    {
      provide: OverlayController,
      useClass: ModalController,
    },
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'sneat-contacts-selector',
  templateUrl: './contacts-selector.component.html',
})
export class ContactsSelectorComponent
  extends SelectorModalComponent<IContactWithBriefAndSpace>
  implements IContactSelectorOptions, OnInit, OnChanges, OnDestroy
{
  private readonly contactRolesByType =
    inject<ContactRolesByType | undefined>(CONTACT_ROLES_BY_TYPE, {
      optional: true,
    }) ?? {};
  private readonly contactusSpaceService = inject(CONTACTUS_SPACE_SERVICE);

  private readonly parentChanged = new Subject<void>();

  protected readonly $parentTab = signal<'existing' | 'new'>('existing');

  protected onParentTabChanged = (event: CustomEvent) => {
    if (!this.allowCreate && event.detail.value === 'new') return;
    this.$parentTab.set(event.detail.value);
  };

  protected readonly $contactTab = signal<'existing' | 'new'>('existing');

  // Supports both the pre-Angular-22 Sneat UI field and its signal-input
  // replacement during the coordinated provider release wave.
  protected readonly $selectMode = computed(() => {
    const selectMode = this.selectMode as unknown;
    return typeof selectMode === 'function'
      ? (selectMode as () => 'single' | 'multiple')()
      : selectMode;
  });

  protected onContactTabChanged = (event: CustomEvent) => {
    if (!this.allowCreate && event.detail.value === 'new') return;
    this.$contactTab.set(event.detail.value);
    if (this.$contactTab() === 'existing') {
      this.selectGroupAndRole$.next({ event });
      // this.newContactCommand$.next('reset');
    }
  };

  private spaceIDChangesCount = 0;

  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input({ required: true }) space?: ISpaceContext;

  // Ionic modal componentProps assign values directly; setters preserve reactivity.
  private readonly $okButtonLabel = signal('OK');

  @Input()
  set okButtonLabel(value: string | undefined) {
    this.$okButtonLabel.set(value || 'OK');
  }

  get okButtonLabel(): string {
    return this.$okButtonLabel();
  }

  private readonly $allowCreate = signal(true);
  @Input()
  set allowCreate(value: boolean) {
    this.$allowCreate.set(value);
    if (!value) {
      this.$parentTab.set('existing');
      this.$contactTab.set('existing');
    }
  }
  get allowCreate(): boolean {
    return this.$allowCreate();
  }

  private effects?: readonly EffectRef[];

  // we can't yet use `$space = input.required` for modal component yet
  protected readonly $space = signal<ISpaceContext>({ id: '' });
  protected readonly $spaceRef = computeSpaceRefFromSpaceContext(this.$space);
  protected readonly $spaceID = computed(() => {
    const spaceID = this.$spaceRef().id;
    // `ContactsSelectorComponent.$spaceID(spaceID=${spaceID})`,
    // this.spaceIDChangesCount,
    if (spaceID && !this.spaceIDChangesCount) {
      this.spaceIDChangesCount += 1;
      // this.setupEffects();
    }
    return spaceID;
  });

  private setupEffects(): void {
    this.destroyEffects();
    this.effects = [effect(() => this.onSpaceIDChanged())];
    // runInInjectionContext(this.injector, () => {
    // 	this.effects = [effect(() => this.onSpaceIDChanged())];
    // });
  }

  private onSpaceIDChanged(): void {
    const spaceID = this.$spaceID();
    this.spaceID$.next(spaceID);
    this.watchContactBriefs();
  }

  // We use it to cancel request to ContactusSpace if space ID changed.
  protected readonly spaceID$ = new Subject<string>();

  readonly parentIcon = input('business-outline');
  readonly contactIcon = input('business-outline');

  // TODO: Skipped for migration because:
  //  This input overrides a field from a superclass, while the superclass field
  //  is not migrated.
  @Input() title = 'Contacts selector';
  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() contactRoleID?: ContactRole;
  private readonly $parentType = signal<ContactType | undefined>(undefined);

  @Input()
  set parentType(value: ContactType | undefined) {
    this.$parentType.set(value);
  }

  get parentType(): ContactType | undefined {
    return this.$parentType();
  }
  // TODO: Skipped for migration because:
  //  This input is used in a control flow expression (e.g. `@if` or `*ngIf`)
  //  and migrating would break narrowing currently.
  @Input() parentRole?: ContactRole;
  private readonly $contactType = signal<ContactType | undefined>(undefined);

  @Input()
  set contactType(value: ContactType | undefined) {
    this.$contactType.set(value);
  }

  get contactType(): ContactType | undefined {
    return this.$contactType();
  }

  private readonly $excludeContactIDs = signal<readonly string[] | undefined>(
    undefined,
  );

  @Input()
  set excludeContactIDs(value: readonly string[] | undefined) {
    this.$excludeContactIDs.set(value);
  }

  get excludeContactIDs(): readonly string[] | undefined {
    return this.$excludeContactIDs();
  }
  private readonly $excludeParentIDs = signal<readonly string[] | undefined>(
    undefined,
  );

  @Input()
  set excludeParentIDs(value: readonly string[] | undefined) {
    this.$excludeParentIDs.set(value);
  }

  get excludeParentIDs(): readonly string[] | undefined {
    return this.$excludeParentIDs();
  }

  protected readonly $contact = signal<IContactContext>({} as IContactContext);
  protected readonly $contactWithDbo = computed<ContactIdAndDboWithSpaceRef>(
    () => {
      const contact = this.$contact();
      let contactWithDbo: ContactIdAndDboWithSpaceRef | undefined;
      if (contact.dbo) {
        // Applying cast to ContactIdAndDboWithSpaceRef as seems to be a bug in TS
        contactWithDbo = contact as ContactIdAndDboWithSpaceRef;
      } else if (contact.brief) {
        contactWithDbo = { ...contact, dbo: contact.brief };
      } else {
        contactWithDbo = { ...contact, dbo: {} as IContactDbo };
      }
      return contactWithDbo;
    },
  );

  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() onSelected?: (
    items?: readonly IContactWithBriefAndSpace[],
  ) => Promise<void>;

  readonly contactRoles: ISelectItem[] = [
    { id: 'agent', title: 'Agent', iconName: 'body-outline' },
    { id: 'buyer', title: 'Buyer', iconName: 'cash-outline' },
    { id: 'freight_agent', title: 'Freight Agent', iconName: 'train-outline' },
    { id: 'dispatcher', title: 'Dispatcher', iconName: 'business-outline' },
    { id: 'shipper', title: 'Shipper', iconName: 'boat-outline' },
  ];

  // @Input() public contacts?: IContactContext[];

  private contactBriefsSub?: Subscription;

  private allContacts?: IContactWithBriefAndSpace[];
  //
  protected readonly parentContacts = signal<
    readonly IContactWithBriefAndSpace[] | undefined
  >(undefined);

  protected readonly $contacts = signal<
    readonly IContactWithCheck[] | undefined
  >(undefined);

  protected readonly $selectedContacts = computed(() =>
    this.$contacts()?.filter((c) => c.isChecked),
  );
  protected readonly $selectedContactsCount = computed(
    () => this.$selectedContacts()?.length || 0,
  );

  protected readonly selectedParent = signal<
    IContactWithBriefAndSpace | undefined
  >(undefined);
  protected selectedContact?: IContactWithCheck;

  protected readonly parentContactID = signal<string | undefined>(undefined);

  // private readonly items$ = new Subject<readonly IContactWithSpace[]>();
  // public readonly items = this.items$.asObservable();

  protected readonly parentItems = signal<ISelectItem[] | undefined>(undefined);

  protected contactItems?: ISelectItem[];

  protected readonly newContactCommand$ = new Subject<NewContactFormCommand>();
  protected readonly $isNewContactCreating = signal(false);

  get label(): string {
    const r = this.contactRoleID;
    return r ? r[0].toUpperCase() + r.substr(1) : 'Contact';
  }

  constructor() {
    super();
    this.setupEffects();
  }

  public ngOnInit(): void {
    if (this.space) {
      // When dynamically creating the component in modal ngOnChanges are not called.
      this.$space.set(this.space);
      // we need to call this as effects would not be set without something consumers
      // this.onSpaceIDChanged();
    }
    const contactType = this.contactType;
    if (contactType) {
      this.$contact.set({
        id: '',
        space: this.$spaceRef(),
        dbo: { type: contactType },
      });
    }
  }

  override ngOnDestroy(): void {
    super.ngOnDestroy();
    this.destroyEffects();
  }

  private destroyEffects(): void {
    this.effects?.forEach((effect) => effect.destroy());
    this.effects = undefined;
  }

  public ngOnChanges(changes: SimpleChanges): void {
    if (changes['space']) {
      // we use @Input() due to modal not able to set signal property
      this.$space.set(this.space || { id: '' });
    }
  }

  private watchContactBriefs(): void {
    const spaceID = this.$spaceID();
    this.contactBriefsSub?.unsubscribe();
    this.contactBriefsSub = this.contactusSpaceService
      .watchContactBriefs(spaceID)
      .pipe(
        this.takeUntilDestroyed(),
        takeUntil(this.spaceID$),
        map((contacts) => {
          const space = this.$space();
          return contacts.map((c) => ({ ...c, space }));
        }),
      )
      .subscribe((contacts) => {
        this.allContacts = contacts;
        // 'ContactSelectorComponent.watchContactBriefs() => contacts:',
        // contacts,
        this.setContacts();
      });
  }

  private setContacts(): void {
    const filterByTypeRoleAndParentID =
      (t?: ContactType, r?: ContactRole, parentID?: string) =>
      (c: IContactWithBrief) => {
        const roleIDs: ContactRole[] = [];
        if (r) {
          roleIDs.push(r);
          if (t && r) {
            const role = this.contactRolesByType[t]?.find(
              (role) => role.id === r,
            );
            if (role?.canBeImpersonatedByRoles?.length) {
              roleIDs.push(...role.canBeImpersonatedByRoles);
            }
          }
        }
        return (
          (!t || c.brief?.type === t) &&
          (!r || roleIDs.some((roleID) => c.brief?.roles?.includes(roleID))) &&
          (!parentID || c.brief?.parentID === parentID)
        );
      };
    const allContactBriefs = this.allContacts;
    const parentType = this.parentType;
    const parentContacts =
      parentType || this.parentRole
        ? allContactBriefs?.filter(
            filterByTypeRoleAndParentID(parentType, this.parentRole),
          ) || []
        : undefined;
    this.parentContacts.set(parentContacts);
    this.$contacts.set(
      allContactBriefs?.filter(
        filterByTypeRoleAndParentID(
          this.contactType,
          this.contactRoleID,
          this.parentContactID(),
        ),
      ),
    );

    const removeExcluded =
      (ids?: readonly string[]) => (c: IContactWithBrief) =>
        !ids?.includes(c.id);
    this.contactItems = this.$contacts()
      ?.filter(removeExcluded(this.excludeContactIDs))
      .map(this.getChildItem);
    this.parentItems.set(
      parentContacts
        ?.filter(removeExcluded(this.excludeParentIDs))
        .map(this.getChildItem),
    );

    if (this.parentType || this.parentRole) {
      if (
        this.allowCreate &&
        !this.parentContactID() &&
        parentContacts &&
        !parentContacts.length
      ) {
        this.$parentTab.set('new');
      }
    }
    // if (this.$contacts && !this.$contacts.length) {
    // 	this.contactTab = 'new';
    // }
    // 'setContacts',
    // this.allContacts,
    // this.contactRoleID,
    // this.contactType,
    // this.$contacts,
    // this.parentType,
    // this.parentRole,
    // this.parentContactID,
    // this.parentContacts,
  }

  private readonly getParentItem = (c: IContactContext): ISelectItem => ({
    id: c.id,
    emoji: countryFlagEmoji(c.brief?.countryID),
    title: `${c.brief?.title || c.id}`,
    iconName: this.parentIcon(),
  });

  private readonly getChildItem = (c: IContactWithBrief): ISelectItem => {
    const { brief } = c;
    let title = brief.title;
    if (!title && brief.names) {
      title = getFullName(brief.names);
    }
    return {
      id: c.id,
      title: title || c.id,
      emoji: countryFlagEmoji(brief.countryID),
      iconName: this.contactIcon(),
    };
  };

  protected onParentContactIDChanged(contactID: string): void {
    // 'ContactsSelectorComponent.onParentContactSelected()',
    // contactID,
    const parentContact = this.parentContacts()?.find(
      (c) => c.id === contactID,
    );
    this.onParentContactChanged(parentContact);
  }

  protected onParentContactCreated(contact: ContactIdAndDboWithSpaceRef): void {
    if (!this.allowCreate) return;
    const parentContact: IContactWithBriefAndSpace = {
      ...contact,
      brief: contact.dbo,
    };
    this.parentItems.update((items) =>
      items
        ? [...items, this.getParentItem(parentContact)]
        : [this.getParentItem(parentContact)],
    );
    this.onParentContactChanged(parentContact);
  }

  protected onNewContactChanged(contact: NewContactBaseDboAndSpaceRef): void {
    if (!this.allowCreate) return;
    this.$contact.set(contact as IContactContext);
  }

  protected onContactChanged(contact: IContactContext): void {
    this.$contact.set(contact);
  }

  protected onContactCreated(contact: IContactWithBrief): void {
    this.selectedContact = {
      ...contact,
      space: this.$spaceRef(),
      isChecked: true,
    };
    this.emitOnSelected(this.selectedContact);
  }

  private onParentContactChanged(contact?: IContactWithBriefAndSpace): void {
    this.$parentTab.set('existing');
    this.selectedParent.set(contact || undefined);
    this.parentContactID.set(contact?.id);
    this.setContacts();
    this.parentChanged.next();
  }

  protected onContactSelected(contactID: string): void {
    const selectedContact = this.$contacts()?.find((c) => c.id === contactID);
    if (!selectedContact) {
      console.error('contact not found by ID', contactID, this.$contacts);
      return;
    }
    this.selectedContact = { ...selectedContact, space: this.$spaceRef() };
    this.emitOnSelected(this.selectedContact);
    // if (this.selectedParent?.dto) {
    // 	const contactBrief = this.selectedParent.dto.relatedContacts?.find(c => c.id === contactID);
    // 	if (contactBrief) {
    // 		const subContact: IContactContext = contactContextFromBrief(this.team, contactBrief);
    // 		this.emitOnSelected(subContact);
    // 	}
    // } else {
    //
    // }
    this.close(undefined);
  }

  protected readonly $isSubmitting = signal(false);

  protected async submitSelected(event: Event): Promise<void> {
    event.stopPropagation();
    event.preventDefault();
    const selectedContacts = this.$selectedContacts();
    if (this.onSelected) {
      this.$isSubmitting.set(true);
      try {
        await this.onSelected(selectedContacts);
      } catch (e) {
        this.errorLogger.logError(e, 'failed to call onSelected callback');
        this.$isSubmitting.set(false);
      }
    } else {
      console.error('onSelected is not set');
    }
  }

  // protected onContactSelected2(contactID: string): void {
  // 	console.log('onContactSelected()', contactID);
  // 	this.selectedContact = this.contacts?.find(c => c.id === contactID);
  // 	if (!this.contactType && this.selectedContact) {
  // 		this.emitOnSelected(this.selectedContact);
  // 		this.close(undefined);
  // 		return;
  // 	}
  // 	const contactType = this.contactType;
  // 	if (contactType) {
  // 		this.contactItems = this.selectedContact?.dto?.relatedContacts?.filter(c => c.type === contactType).map(c => ({
  // 			id: c.id,
  // 			title: ((c.title + ' - ') + (c.address?.lines?.join(', ') || '')).trim(),
  // 		}));
  // 	}
  // 	this.newLocationContact = {
  // 		id: '',
  // 		team: this.team,
  // 		dto: {
  // 			type: 'location',
  // 			countryID: this.selectedContact?.dto?.countryID,
  // 			address: this.selectedContact?.dto?.address,
  // 		},
  // 	};
  // }

  protected emitOnSelected(contact?: IContactWithBriefAndSpace): void {
    if (this.onSelected) {
      this.onSelected(contact ? [contact] : undefined).catch(
        this.errorLogger.logErrorHandler('Failed to call onSelected callback'),
      );
    } else {
      console.warn(
        'instance ContactSelectorComponent has unset `onSelected` input callback.',
      );
    }
  }

  protected cancel(event: Event): void {
    event.stopPropagation();
    event.preventDefault();
    this.modalController
      .dismiss()
      .catch(
        this.errorLogger.logErrorHandler(
          'Failed to close contacts selector modal',
        ),
      );
  }

  protected readonly selectGroupAndRole$ = new BehaviorSubject<
    IContactAddEventArgs | undefined
  >(undefined);

  protected switchToNewContact(args: IContactAddEventArgs): void {
    args.event.stopPropagation();
    args.event.preventDefault();
    if (!this.allowCreate) return;
    this.$contactTab.set('new');
    this.selectGroupAndRole$.next(args);
  }

  protected readonly contactClicked = (
    event: Event,
    contact: IContactWithBrief,
  ): void => {
    event.preventDefault();
    event.stopPropagation();
    this.$contacts.update((contacts) =>
      contacts?.map((c) =>
        c.id === contact.id ? { ...c, isChecked: !c.isChecked } : c,
      ),
    );
    // 'ContactsSelectorComponent.contactClicked() => $selectedContacts:',
    // this.$selectedContacts(),
  };
}
