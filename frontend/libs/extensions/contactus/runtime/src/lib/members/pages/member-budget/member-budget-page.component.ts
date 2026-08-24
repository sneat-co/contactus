import { Component, inject, ChangeDetectionStrategy } from '@angular/core';
import {
  IonBackButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { MemberBasePage } from '../member-base-page';
import { ContactService } from '../../../services';

@Component({
  selector: 'sneat-member-budget',
  templateUrl: './member-budget-page.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonContent,
  ],
})
export class MemberBudgetPageComponent extends MemberBasePage {
  constructor() {
    super(inject(ContactService));
  }
}
