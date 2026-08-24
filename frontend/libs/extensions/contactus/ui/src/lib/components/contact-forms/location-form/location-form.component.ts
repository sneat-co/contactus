import {
  Component,
  EventEmitter,
  input,
  Input,
  OnChanges,
  Output,
  SimpleChanges,
  ViewChild,
  inject,
  ChangeDetectionStrategy,
} from '@angular/core';
import {
  FormControl,
  FormGroup,
  FormsModule,
  ReactiveFormsModule,
  Validators,
} from '@angular/forms';
import {
  IonButton,
  IonCard,
  IonCardContent,
  IonIcon,
  IonInput,
  IonItem,
  IonItemDivider,
  IonLabel,
  IonSpinner,
} from '@ionic/angular';
import { createSetFocusToInput } from '@sneat/ui';
import {
  CONTACT_SERVICE,
  ContactRole,
  ContactType,
  IAddress,
  IContactBrief,
  IContactContext,
  IContactDbo,
  IContactWithDboAndSpace,
  IContactWithOptionalDbo,
  ICreateContactRequest,
} from '@sneat/extension-contactus-contract';
import { ErrorLogger, IErrorLogger } from '@sneat/core';
import {
  computeSpaceRefFromSpaceContext,
  ISpaceContext,
} from '@sneat/space-models';
import { AddressFormComponent } from '../../address-form';

@Component({
  selector: 'sneat-location-form',
  templateUrl: './location-form.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    AddressFormComponent,
    ReactiveFormsModule,
    IonCard,
    IonItemDivider,
    IonItem,
    IonLabel,
    IonInput,
    IonCardContent,
    IonButton,
    IonIcon,
    IonSpinner,
  ],
})
export class LocationFormComponent implements OnChanges {
  private readonly errorLogger = inject<IErrorLogger>(ErrorLogger);
  private readonly contactService = inject(CONTACT_SERVICE);

  public readonly $space = input.required<ISpaceContext>();
  protected readonly $spaceRef = computeSpaceRefFromSpaceContext(this.$space);

  readonly contactRole = input<ContactRole>();
  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() countryID = '';
  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() location?: IContactWithOptionalDbo;
  readonly parentContact = input<IContactContext>();
  readonly hideSubmitButton = input(false);
  readonly label = input('Location details');
  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() contactType: ContactType = 'location';

  @Output() readonly locationChange =
    new EventEmitter<IContactWithOptionalDbo>();

  @Output() readonly locationCreated =
    new EventEmitter<IContactWithOptionalDbo>();

  @ViewChild('titleInput', { static: false }) titleInput?: IonInput;

  isCreating = false;

  protected readonly title = new FormControl<string>('', Validators.required);

  protected readonly form = new FormGroup({
    title: this.title,
  });

  addressText = '';

  get disabled(): boolean {
    return this.isCreating;
  }

  private readonly setFocusToInput = createSetFocusToInput(this.errorLogger);

  onAddressChanged(address: IAddress): void {
    if (!this.location) {
      return;
    }
    this.location = {
      ...this.location,
      dbo: {
        ...this.location?.dbo,
        type: this.contactType,
        address,
      },
    };
    this.locationChange.emit(this.location);
  }

  onTitleChanged(): void {
    if (!this.location) {
      const title = this.title.value || '';
      const brief: IContactBrief = { type: this.contactType, title };
      this.location = {
        id: '',
        // team: this.team,
        brief,
      };
    }
    const title = this.title.value || '';
    const dbo = (this.location.dbo || this.location.brief) as IContactDbo;
    this.location = {
      ...this.location,
      dbo: { ...dbo, title },
    };
    this.locationChange.emit(this.location);
  }

  private emitContactChange(): void {
    this.locationChange.emit(this.location);
  }

  private readonly onContactCreated = (
    contact: IContactWithDboAndSpace,
  ): void => {
    // contact = { ...contact, parentContact: this.parentContact };
    this.location = contact;
    this.emitContactChange();
    this.locationCreated.emit(contact);
  };

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['contactType']) {
      if (!this.location?.dbo && this.contactType) {
        this.location = {
          id: this.location?.id || '',
          // team: this.team,
          brief: { type: this.contactType },
        };
        this.emitContactChange();
      }
    }
    if (changes['parentContact']) {
      const parentContact = this.parentContact();
      if (parentContact?.brief?.countryID && !this.countryID) {
        this.countryID = parentContact.brief?.countryID || '';
        this.setFocusToTitle();
      }
    }
  }

  private setFocusToTitle(): void {
    setTimeout(() => {
      throw new Error('Fix for standalone');
      // this.setFocusToInput(this.titleInput);
    }, 100);
  }

  submit(): void {
    const contactDto = this.location?.dbo;
    if (!contactDto) {
      alert('contact brief is not defined');
      return;
    }
    if (!this.$spaceRef().id) {
      return;
    }
    // if (!this.parentContact) {
    // 	return;
    // }
    const { title } = contactDto;
    const { address } = contactDto || { type: this.contactType };
    if (!title) {
      alert('title is required');
      return;
    }
    if (!address) {
      alert('address is required');
      return;
    }
    if (!address.countryID) {
      alert('country is required');
      return;
    }
    if (!address.city) {
      alert('city is required');
      return;
    }
    if (!address.lines) {
      alert('address lines are required');
      return;
    }
    const space = this.$spaceRef();
    const request: ICreateContactRequest = {
      status: 'active',
      spaceID: space.id,
      type: 'location',
      parentContactID: this.parentContact()?.id,
      location: {
        title,
        address,
      },
    };
    this.isCreating = true;
    this.contactService.createContact(space, request).subscribe({
      next: this.onContactCreated,
      error: (err: unknown) => {
        this.errorLogger.logError(err, 'Failed to create new contact');
        this.isCreating = false;
      },
    });
  }
}
