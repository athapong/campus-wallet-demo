import { useSession } from '../lib/session'

export default function Settings() {
  const { userId } = useSession()
  return (
    <section className="screen">
      <h1>ตั้งค่า</h1>
      <div className="card">
        <p>ยังไม่มีการตั้งค่าในเวอร์ชันสาธิตนี้</p>
        <p className="muted">
          บัญชีที่ใช้อยู่: <code>{userId}</code>
        </p>
        <p className="muted">แอปนี้ใช้เงินจำลองเท่านั้น ไม่มีเงินจริงเคลื่อนไหว</p>
      </div>
    </section>
  )
}
