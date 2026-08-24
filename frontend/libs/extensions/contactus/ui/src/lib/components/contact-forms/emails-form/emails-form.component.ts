import {
  Component,
  EventEmitter,
  Input,
  OnChanges,
  Output,
  SimpleChanges,
  ChangeDetectionStrategy,
  input,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  IonCard,
  IonCol,
  IonGrid,
  IonIcon,
  IonInput,
  IonItem,
  IonItemDivider,
  IonLabel,
  IonRow,
  IonSelect,
  IonSelectOption,
} from '@ionic/angular';
import { IEmail } from '@sneat/extension-contactus-contract';

type EmailType = 'personal' | 'work';

const emailTypes: { id: EmailType; title: string }[] = [
  { id: 'personal', title: 'Personal' },
  { id: 'work', title: 'Work' },
];

interface emailInput {
  type: EmailType;
  address: string;
}

const emptyEmails: emailInput[] = [
  { type: 'personal', address: '' },
  { type: 'work', address: '' },
];

@Component({
  imports: [
    FormsModule,
    IonCard,
    IonItemDivider,
    IonLabel,
    IonIcon,
    IonGrid,
    IonRow,
    IonCol,
    IonItem,
    IonSelect,
    IonSelectOption,
    IonInput,
  ],
  selector: 'sneat-emails-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './emails-form.component.html',
})
export class EmailsFormComponent implements OnChanges {
  readonly types = emailTypes;

  readonly hideHeader = input(false);
  readonly isActiveInWizard = input(false);
  readonly disabled = input(false);

  emailInputs: readonly emailInput[] = emptyEmails;

  // TODO: Skipped for migration because:
  //  Your application code writes to the input. This prevents migration.
  @Input() emails?: readonly IEmail[];
  @Output() readonly emailsChange = new EventEmitter<readonly IEmail[]>();

  ngOnChanges(changes: SimpleChanges): void {
    const emailsChange = changes['emails'];
    // 'EmailsFormComponent.ngOnChanges(), emailsChange',
    // emailsChange,
    if (emailsChange && (this.emails?.length || 0) === 0) {
      this.emailInputs = emptyEmails;
    }
  }

  typeChanged(event: Event): void {
    event.stopPropagation();
    this.setEmailsOnInputChanged();
  }

  addressChanged(event: Event): void {
    event.stopPropagation();
    this.setEmailsOnInputChanged();
  }

  private setEmailsOnInputChanged(): void {
    this.emails = [...this.emailInputs].filter((email) => !!email.address);
    if (this.emails.length === 0) {
      this.emails = undefined;
    }
    this.emailsChange.emit(this.emails);
  }
}
