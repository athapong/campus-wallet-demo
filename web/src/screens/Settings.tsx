import { currentUser } from '../api/client.ts';

// Placeholder: the brief puts every setting out of scope. It shows who this tab acts as.
export function Settings() {
  return (
    <section className="panel">
      <h1>ตั้งค่า</h1>
      <dl className="facts">
        <dt>ผู้ใช้ในแท็บนี้</dt>
        <dd>{currentUser()}</dd>
      </dl>
      <p className="empty">เปลี่ยนผู้ใช้ได้ด้วย ?as=stu-002 ในที่อยู่หน้าเว็บ ยังไม่มีการตั้งค่าอื่นในเวอร์ชันสาธิตนี้</p>
    </section>
  );
}
