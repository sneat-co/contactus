import {
  Component,
  EventEmitter,
  Input,
  Output,
  inject,
  ChangeDetectionStrategy,
  input,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  IonButton,
  IonInput,
  IonItem,
  IonLabel,
  IonSpinner,
} from '@ionic/angular';
import {
  CONTACT_SERVICE,
  ContactRole,
  ContactType,
  IContactWithBrief,
  ICreateContactBasicRequest,
} from '@sneat/extension-contactus-contract';
import { ErrorLogger, IErrorLogger } from '@sneat/core';
import { ISpaceContext } from '@sneat/space-models';

@Component({
  selector: 'sneat-basic-contact-form',
  templateUrl: './basic-contact-form.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [IonItem, IonInput, FormsModule, IonButton, IonLabel, IonSpinner],
})
export class BasicContactFormComponent {
  private readonly errorLogger = inject<IErrorLogger>(ErrorLogger);
  private readonly contactService = inject(CONTACT_SERVICE);

  readonly parentContact = input<IContactWithBrief>();
  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input({ required: true }) space?: ISpaceContext;
  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() contactType?: ContactType;

  // @Input() contactRole?: ContactRole; // use contactRoles to support multiple roles
  readonly contactRoles = input<ContactRole[]>();

  @Output() readonly contactChange = new EventEmitter<IContactWithBrief>();
  @Output() readonly contactCreated = new EventEmitter<IContactWithBrief>();

  isSubmitting = false;
  isCreated = false;

  title = '';

  createContact(event: Event): void {
    event.stopPropagation();
    if (!this.space) {
      console.error('space is required');
      return;
    }
    if (!this.contactType) {
      console.error('contactType is required');
      return;
    }
    const request: ICreateContactBasicRequest = {
      spaceID: this.space.id,
      type: this.contactType,
      // type: this.contactType,
      roles: this.contactRoles(),
      parentContactID: this.parentContact()?.id,
      status: 'active',
      basic: {
        title: this.title,
      },
    };
    this.isSubmitting = true;

    this.contactService.createContact(this.space, request).subscribe({
      next: (contact) => {
        this.isCreated = true;
        this.contactCreated.emit(contact);
      },
      error: (err: unknown) => {
        this.isSubmitting = false;
        this.errorLogger.logError(
          err,
          `Failed to create new [${this.contactType}]`,
        );
      },
    });
  }
}
